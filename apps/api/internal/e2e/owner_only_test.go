package e2e

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type caller string

const (
	theOwner      caller = "only the owner"
	theConsole    caller = "only the server's own command line"
	readers       caller = "anyone signed in, about what they can see"
	writers       caller = "anyone signed in who can write, to what they can see"
	aCredential   caller = "whoever holds the link, code or password it takes"
	serverItself  caller = "the server's own background work"
	takesNoCaller caller = "the code that starts the server"
)

var serviceMethods = map[caller]string{
	theOwner: `AuthorizeOAuth ChangePassword CheckUpdate CreateAPIToken DisableTOTP EnableTOTP Events ExportReadableZip ExportZip ImportZip ListAPITokens ListOAuthGrants
		ListSessions OAuthClientName RegisterPushDevice RevokeAPIToken RevokeOAuthGrant RevokeOtherSessions RevokeSession SetupTOTP TriggerUpdate UnregisterPushDevice`,
	theConsole: `CountItems CreateAPITokenCLI CreatePasswordResetLink CreateSetupInvite EnsureDevAccount RunMaintenance Snapshot`,
	readers: `CheckUpdateForAI EntityLinks EntitySeries FileDownloadLink FileVariant GetArticleCopy GetEntity GetSeries GetSettings InspectFile ListActivity ListBookEditions ListEntities
		ListNotifications ListPhotoDuplicates ListPhotos ListRelations ListSchedule ListSeries ListTrash MusicStats PhotosOnThisDay PinnedNotes ReadFileTable ReadFileText RenderPDFPages Rows
		Search SearchCatalog ShowProgress SignOut TitlesInLibrary UpNext`,
	writers: `AbortUpload AddCatalogTitle AddTitle AddTitles ApplyUpdate ChangeSeries CompleteTask CopyFile CreateArchive CreateEntity CreateFileFromContent DeleteEntity EditEntityBody
		EditFileText EditText ExtractArchiveFile ExtractPDFPages FileUploadLink FinishUpload LinkEntities MarkNotificationsRead MergePDFs PutUploadPart RecordListen RefreshPodcast
		RefreshTitle RestoreEntity RotatePhoto SaveFromURL SetBookEdition SetEpisodeDone SetPlaylistTracks SetSeriesItems StartUpload TransformImageFile TransformMediaFile UndoActivity
		UnlinkEntities UpdateEntity UpdateSetting UploadFile`,
	aCredential: `AcceptPasswordReset AcceptSetupInvite AuthenticateBearer AuthenticateSession ExchangeOAuthCode HasAccount OpenFileLink RefreshOAuthToken RegisterOAuthClient SignIn
		UseUploadLink ValidatePasswordReset ValidateSetupInvite VerifyLoginTOTP`,
	serverItself:  `EnsureBuiltins GetSettingBool GetSettingString Shutdown StartBackground`,
	takesNoCaller: `Config Explain OnLeaseLost SetUpdateTrigger Storage`,
}

func callEmpty(svc *service.Service, method string, ctx context.Context) error {
	fn := reflect.ValueOf(svc).MethodByName(method)
	in := []reflect.Value{reflect.ValueOf(ctx)}
	for i := 1; i < fn.Type().NumIn(); i++ {
		in = append(in, reflect.Zero(fn.Type().In(i)))
	}
	if method == "AddTitles" {
		in[1] = reflect.ValueOf(make([]service.TitleRequest, 1))
	}
	for _, out := range fn.Call(in) {
		if added, ok := out.Interface().([]service.TitleResult); ok {
			for _, known := range []error{domain.ErrForbidden, domain.ErrUnauthorized} {
				if added[0].Error == known.Error() {
					return known
				}
			}
		}
		if err, ok := out.Interface().(error); ok {
			return err
		}
	}
	return nil
}

func TestEveryServiceMethodChecksWhoCallsIt(t *testing.T) {
	o, cookies := newOwnerServer(t)
	allowed := map[string]caller{}
	for who, names := range serviceMethods {
		for _, name := range strings.Fields(names) {
			if _, twice := allowed[name]; twice {
				t.Errorf("%s is listed twice", name)
			}
			allowed[name] = who
		}
	}
	as := map[string]context.Context{}
	for _, scope := range []string{"read", "write"} {
		p, err := o.svc.AuthenticateBearer(context.Background(), o.token(cookies, scope))
		if err != nil {
			t.Fatal(err)
		}
		as[scope] = domain.WithPrincipal(context.Background(), p)
	}
	d := storeOf(o.svc).DB()
	before := dump(t, d, nil)
	typ := reflect.TypeFor[*service.Service]()
	for i := range typ.NumMethod() {
		name := typ.Method(i).Name
		who, ok := allowed[name]
		if !ok {
			t.Errorf("service.%s is new: say in serviceMethods who may call it", name)
			continue
		}
		delete(allowed, name)
		switch who {
		case theOwner, theConsole:
			for scope, ctx := range as {
				if err := callEmpty(o.svc, name, ctx); !errors.Is(err, domain.ErrForbidden) {
					t.Errorf("a %s token called service.%s: %v", scope, name, err)
				}
			}
		case writers:
			if err := callEmpty(o.svc, name, as["read"]); !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("a read-only token called service.%s: %v", name, err)
			}
		}
		if who == theOwner || who == readers || who == writers {
			if err := callEmpty(o.svc, name, context.Background()); !errors.Is(err, domain.ErrUnauthorized) {
				t.Errorf("nobody signed in called service.%s: %v", name, err)
			}
		}
	}
	for name := range allowed {
		t.Errorf("service.%s is listed and doesn't exist", name)
	}
	if changed := difference(before, dump(t, d, nil)); len(changed) > 0 {
		t.Errorf("the refused calls changed\n%s", strings.Join(changed, "\n"))
	}
}

func TestOnlyTheOwnerReachesOwnerRoutes(t *testing.T) {
	startReleases(t)
	lib := buildLibrary(t)
	guarded := lib.copyOf(t, lib.withSecrets)
	before := dump(t, storeOf(guarded.svc).DB(), nil)
	for name, r := range walkedRoutes {
		if !r.ownerOnly {
			continue
		}
		method, _, _ := strings.Cut(name, " ")
		var calls []call
		for _, c := range r.calls {
			calls = append(calls, lib.fill(t, c)...)
		}
		t.Run(name, func(t *testing.T) {
			for _, c := range calls {
				for _, scope := range []string{"read", "write"} {
					if got := lib.overHTTP(guarded, method, lib.tokens[scope])(t, c); !strings.HasPrefix(got, "403 ") {
						t.Errorf("a %s token: %s", scope, short(got))
					}
				}
			}
			t.Run("as the owner", func(t *testing.T) {
				t.Parallel()
				mine := lib.copyOf(t, lib.withSecrets)
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(ctx, method, mine.ts.URL+calls[0].at, strings.NewReader(calls[0].body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(lib.session)
				res, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusUnauthorized || res.StatusCode >= 500 {
					t.Errorf("the owner gets %d", res.StatusCode)
				}
			})
		})
	}
	if changed := difference(before, dump(t, storeOf(guarded.svc).DB(), nil)); len(changed) > 0 {
		t.Errorf("the refused calls changed\n%s", strings.Join(changed, "\n"))
	}
}

func TestOnlyTheOwnerLocksAndAllowsUpdates(t *testing.T) {
	svc, _ := newTestService(t)
	owner, ai := userCtx("owner"), aiCtx("Claude")
	note := add(t, svc, service.CreateEntityInput{Type: "note", Title: "Plan"})
	if err := svc.UpdateSetting(owner, "allow_ai_updates", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateSetting(owner, "allow_ai_updates", false); err != nil {
		t.Fatal(err)
	}
	off := lastActivity(t, svc, owner, nil).ID
	yes, no := true, false
	for what, try := range map[string]func() error{
		"lock an item": func() error {
			_, err := svc.UpdateEntity(ai, note, service.UpdateEntityInput{Locked: &yes})
			return err
		},
		"unlock an item": func() error { _, err := svc.UpdateEntity(ai, note, service.UpdateEntityInput{Locked: &no}); return err },
		"make a locked one": func() error {
			_, err := svc.CreateEntity(ai, service.CreateEntityInput{Type: "note", Title: "Mine", Locked: true})
			return err
		},
		"allow updates":            func() error { return svc.UpdateSetting(ai, "allow_ai_updates", true) },
		"undo turning updates off": func() error { return svc.UndoActivity(ai, off) },
		"make a token":             func() error { _, _, err := svc.CreateAPIToken(ai, "mine", "write"); return err },
		"revoke a token":           func() error { return svc.RevokeAPIToken(ai, uuid.New()) },
	} {
		if err := try(); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("an AI could %s: %v", what, err)
		}
	}
	if svc.GetSettingBool(owner, "allow_ai_updates") {
		t.Error("an AI turned updates on")
	}
}
