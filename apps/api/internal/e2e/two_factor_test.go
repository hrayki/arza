package e2e

import (
	"context"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/auth"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func twoFactor(t *testing.T) (svc *service.Service, code string, recovery []string, challenge func() string) {
	t.Helper()
	svc, _ = newTestService(t)
	ctx := context.Background()
	if err := svc.EnsureDevAccount(ctx, "owner", "arza-dev-password"); err != nil {
		t.Fatal(err)
	}
	setup, err := svc.SetupTOTP(userCtx("owner"))
	if err != nil {
		t.Fatal(err)
	}
	code = testTOTPCode(t, setup.Secret)
	if recovery, err = svc.EnableTOTP(userCtx("owner"), code); err != nil {
		t.Fatal(err)
	}
	run(t, svc, `UPDATE account SET totp_last_step = 0`)
	return svc, code, recovery, func() string {
		t.Helper()
		res, err := svc.SignIn(ctx, "owner", "arza-dev-password", "test")
		if err != nil || res.ChallengeToken == "" {
			t.Fatalf("sign in: %+v %v", res, err)
		}
		return res.ChallengeToken
	}
}

func atOnce(n int, try func(i int) error) int {
	var passed atomic.Int32
	var ready, done sync.WaitGroup
	ready.Add(n)
	for i := range n {
		done.Go(func() {
			ready.Done()
			ready.Wait()
			if try(i) == nil {
				passed.Add(1)
			}
		})
	}
	done.Wait()
	return int(passed.Load())
}

func TestACodeSignsInOnce(t *testing.T) {
	svc, code, recovery, challenge := twoFactor(t)
	ctx := context.Background()
	for name, c := range map[string]string{"code": code, "recovery code": recovery[0]} {
		var challenges []string
		for range 8 {
			challenges = append(challenges, challenge())
		}
		if n := atOnce(8, func(i int) error {
			_, _, err := svc.VerifyLoginTOTP(ctx, challenges[i], c, "test")
			return err
		}); n != 1 {
			t.Errorf("one %s sent 8 times at once signed in %d times", name, n)
		}
		if _, _, err := svc.VerifyLoginTOTP(ctx, challenge(), c, "test"); err == nil {
			t.Errorf("a used %s signed in again", name)
		}
	}
}

func TestARecoveryCodeDoesNotBringOldCodesBack(t *testing.T) {
	svc, code, recovery, challenge := twoFactor(t)
	ctx := context.Background()
	if _, _, err := svc.VerifyLoginTOTP(ctx, challenge(), code, "test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.VerifyLoginTOTP(ctx, challenge(), recovery[0], "test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.VerifyLoginTOTP(ctx, challenge(), code, "test"); err == nil {
		t.Fatal("a used code signed in again after a recovery code was used")
	}
	if _, _, err := svc.VerifyLoginTOTP(ctx, challenge(), recovery[1], "test"); err != nil {
		t.Fatalf("the next recovery code: %v", err)
	}
}

func TestGuessesSentAtOnceStopAtTheLimit(t *testing.T) {
	svc, _, recovery, _ := twoFactor(t)
	ctx := context.Background()
	const rounds, guesses = 40, 40
	passed := 0
	for round := range rounds {
		run(t, svc, `UPDATE account SET recovery_codes_json = ?`, `["`+hex.EncodeToString(auth.HashToken(recovery[0]))+`"]`)
		challenge := fmt.Sprintf("challenge-%d", round)
		run(t, svc, `INSERT INTO login_challenges (token_hash, expires_at) VALUES (?, '2999-01-01T00:00:00Z')`, auth.HashToken(challenge))
		passed += atOnce(guesses, func(i int) error {
			code := "000000"
			if i == round {
				code = recovery[0]
			}
			_, _, err := svc.VerifyLoginTOTP(ctx, challenge, code, "test")
			return err
		})
	}
	if passed > rounds/2 {
		t.Fatalf("the right code among %d guesses sent at once got in %d of %d times; five guesses allow about 5", guesses, passed, rounds)
	}
	if n := scan[int](t, svc, `SELECT count(*) FROM login_challenges`); n != 0 {
		t.Fatalf("%d sign-ins are still open", n)
	}
}

func TestAPasswordResetEndsSignInsThatStartedBefore(t *testing.T) {
	svc, code, _, challenge := twoFactor(t)
	ctx := context.Background()
	started := challenge()
	link, err := svc.CreatePasswordResetLink(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptPasswordReset(ctx, link, "a-new-password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.VerifyLoginTOTP(ctx, started, code, "test"); err == nil {
		t.Fatal("a sign-in started with the old password was finished after the reset")
	}
}
