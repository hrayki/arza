package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/exercise"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Server) registerRoutes() {
	api := s.api

	huma.Register(api, huma.Operation{OperationID: "authStatus", Method: http.MethodGet, Path: "/api/v1/auth/status"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body service.AuthStatus }, error) {
			has, err := s.svc.HasAccount(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			st := service.AuthStatus{HasAccount: has}
			if p, ok := domain.PrincipalFrom(ctx); ok {
				st.SignedIn = true
				st.Username = p.Username
				st.TwoFactor = p.TwoFactor
			}
			return &struct{ Body service.AuthStatus }{Body: st}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "validateInvite", Method: http.MethodGet, Path: "/api/v1/auth/invite/{token}"},
		func(ctx context.Context, in *struct {
			Token string `path:"token"`
		}) (*struct {
			Body struct {
				Valid bool `json:"valid"`
			}
		}, error) {
			if err := s.svc.ValidateSetupInvite(ctx, in.Token); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Valid bool `json:"valid"`
				}
			}{}
			out.Body.Valid = true
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "acceptInvite", Method: http.MethodPost, Path: "/api/v1/auth/invite/accept"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Token    string `json:"token"`
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username string `json:"username"`
				Token    string `json:"token"`
			}
		}, error) {
			tok, acc, err := s.svc.AcceptSetupInvite(ctx, in.Body.Token, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username string `json:"username"`
					Token    string `json:"token"`
				}
			}{
				SetCookie: s.makeCookie(tok),
			}
			out.Body.Username = acc.Username
			out.Body.Token = tok
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "validatePasswordReset", Method: http.MethodGet, Path: "/api/v1/auth/reset/{token}"},
		func(ctx context.Context, in *struct {
			Token string `path:"token"`
		}) (*struct {
			Body struct {
				Valid bool `json:"valid"`
			}
		}, error) {
			if err := s.svc.ValidatePasswordReset(ctx, in.Token); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Valid bool `json:"valid"`
				}
			}{}
			out.Body.Valid = true
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "resetPassword", Method: http.MethodPost, Path: "/api/v1/auth/reset"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token    string `json:"token"`
				Password string `json:"password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.AcceptPasswordReset(ctx, in.Body.Token, in.Body.Password))
		})

	huma.Register(api, huma.Operation{OperationID: "getOAuthClient", Method: http.MethodGet, Path: "/api/v1/oauth/clients/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Name string `json:"name"`
			}
		}, error) {
			name, err := s.svc.OAuthClientName(ctx, in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Name string `json:"name"`
				}
			}{}
			out.Body.Name = name
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "signIn", Method: http.MethodPost, Path: "/api/v1/auth/login"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username       string `json:"username,omitempty"`
				Token          string `json:"token,omitempty"`
				TwoFactor      bool   `json:"two_factor,omitempty"`
				ChallengeToken string `json:"challenge_token,omitempty"`
			}
		}, error) {
			res, err := s.svc.SignIn(ctx, in.Body.Username, in.Body.Password, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username       string `json:"username,omitempty"`
					Token          string `json:"token,omitempty"`
					TwoFactor      bool   `json:"two_factor,omitempty"`
					ChallengeToken string `json:"challenge_token,omitempty"`
				}
			}{}
			if res.SessionToken != "" {
				out.SetCookie = s.makeCookie(res.SessionToken)
				out.Body.Token = res.SessionToken
			}
			out.Body.Username = res.Username
			out.Body.TwoFactor = res.TwoFactor
			out.Body.ChallengeToken = res.ChallengeToken
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "verifyTOTP", Method: http.MethodPost, Path: "/api/v1/auth/login/totp"},
		func(ctx context.Context, in *struct {
			UserAgent string `header:"User-Agent"`
			Body      struct {
				ChallengeToken string `json:"challenge_token"`
				Code           string `json:"code"`
			}
		}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
			Body      struct {
				Username string `json:"username"`
				Token    string `json:"token"`
			}
		}, error) {
			tok, acc, err := s.svc.VerifyLoginTOTP(ctx, in.Body.ChallengeToken, in.Body.Code, in.UserAgent)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
				Body      struct {
					Username string `json:"username"`
					Token    string `json:"token"`
				}
			}{SetCookie: s.makeCookie(tok)}
			out.Body.Username = acc.Username
			out.Body.Token = tok
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "signOut", Method: http.MethodPost, Path: "/api/v1/auth/logout"},
		func(ctx context.Context, _ *struct{}) (*struct {
			SetCookie http.Cookie `header:"Set-Cookie"`
		}, error) {
			_ = s.svc.SignOut(ctx)
			return &struct {
				SetCookie http.Cookie `header:"Set-Cookie"`
			}{SetCookie: http.Cookie{Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "changePassword", Method: http.MethodPost, Path: "/api/v1/account/password"},
		func(ctx context.Context, in *struct {
			Body struct {
				CurrentPassword string `json:"current_password"`
				NewPassword     string `json:"new_password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.ChangePassword(ctx, in.Body.CurrentPassword, in.Body.NewPassword))
		})

	huma.Register(api, huma.Operation{OperationID: "setupTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/setup"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body *service.TOTPSetup }, error) {
			res, err := s.svc.SetupTOTP(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.TOTPSetup }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "enableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/enable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Code string `json:"code"`
			}
		}) (*struct {
			Body struct {
				RecoveryCodes []string `json:"recovery_codes"`
			}
		}, error) {
			codes, err := s.svc.EnableTOTP(ctx, in.Body.Code)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					RecoveryCodes []string `json:"recovery_codes"`
				}
			}{}
			out.Body.RecoveryCodes = codes
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "disableTOTP", Method: http.MethodPost, Path: "/api/v1/account/totp/disable"},
		func(ctx context.Context, in *struct {
			Body struct {
				Password string `json:"password"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.DisableTOTP(ctx, in.Body.Password))
		})

	huma.Register(api, huma.Operation{OperationID: "checkUpdate", Method: http.MethodGet, Path: "/api/v1/system/update"},
		func(ctx context.Context, in *struct {
			Refresh bool `query:"refresh"`
		}) (*struct{ Body *service.UpdateInfo }, error) {
			res, err := s.svc.CheckUpdate(ctx, Version, in.Refresh)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.UpdateInfo }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "triggerUpdate", Method: http.MethodPost, Path: "/api/v1/system/update"},
		func(ctx context.Context, _ *struct{}) (*struct {
			Body struct {
				Starting bool `json:"starting"`
			}
		}, error) {
			if err := s.svc.TriggerUpdate(ctx); err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Starting bool `json:"starting"`
				}
			}{}
			out.Body.Starting = true
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listTokens", Method: http.MethodGet, Path: "/api/v1/account/tokens"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.APIToken }, error) {
			res, err := s.svc.ListAPITokens(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.APIToken }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "createToken", Method: http.MethodPost, Path: "/api/v1/account/tokens"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name  string `json:"name"`
				Scope string `json:"scope,omitempty"`
			}
		}) (*struct {
			Body struct {
				Token string          `json:"token"`
				Item  *store.APIToken `json:"item"`
			}
		}, error) {
			raw, item, err := s.svc.CreateAPIToken(ctx, in.Body.Name, in.Body.Scope)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Token string          `json:"token"`
					Item  *store.APIToken `json:"item"`
				}
			}{}
			out.Body.Token = raw
			out.Body.Item = item
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "revokeToken", Method: http.MethodDelete, Path: "/api/v1/account/tokens/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeAPIToken(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "listSessions", Method: http.MethodGet, Path: "/api/v1/account/sessions"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.SessionInfo }, error) {
			res, err := s.svc.ListSessions(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.SessionInfo }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "revokeSession", Method: http.MethodDelete, Path: "/api/v1/account/sessions/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeSession(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "revokeOtherSessions", Method: http.MethodDelete, Path: "/api/v1/account/sessions"},
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.RevokeOtherSessions(ctx))
		})

	huma.Register(api, huma.Operation{OperationID: "listOAuthGrants", Method: http.MethodGet, Path: "/api/v1/account/oauth-grants"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.OAuthGrant }, error) {
			res, err := s.svc.ListOAuthGrants(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.OAuthGrant }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "revokeOAuthGrant", Method: http.MethodDelete, Path: "/api/v1/account/oauth-grants/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RevokeOAuthGrant(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "listTypes", Method: http.MethodGet, Path: "/api/v1/types"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []*domain.EntityType }, error) {
			return &struct{ Body []*domain.EntityType }{Body: domain.Types()}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listEntities", Method: http.MethodGet, Path: "/api/v1/entities"},
		func(ctx context.Context, in *struct {
			Type     string `query:"type"`
			ParentID string `query:"parent_id"`
			RootOnly bool   `query:"root_only"`
			Limit    int    `query:"limit"`
			Offset   int    `query:"offset"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				for _, t := range strings.Split(in.Type, ",") {
					if s := strings.TrimSpace(t); s != "" {
						types = append(types, s)
					}
				}
			}
			pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListEntities(ctx, store.ListFilter{
				Types: types, ParentID: pid, RootOnly: in.RootOnly, Limit: in.Limit, Offset: in.Offset,
			})
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "createEntity", Method: http.MethodPost, Path: "/api/v1/entities"},
		func(ctx context.Context, in *struct{ Body service.CreateEntityInput }) (*struct{ Body *domain.Entity }, error) {
			res, err := s.svc.CreateEntity(ctx, in.Body)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "getEntity", Method: http.MethodGet, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Entity    *domain.Entity    `json:"entity"`
				Relations []domain.Relation `json:"relations"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.GetEntity(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			rels, _ := s.svc.ListRelations(ctx, id)
			out := &struct {
				Body struct {
					Entity    *domain.Entity    `json:"entity"`
					Relations []domain.Relation `json:"relations"`
				}
			}{}
			out.Body.Entity = e
			out.Body.Relations = rels
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "updateEntity", Method: http.MethodPatch, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body service.UpdateEntityInput
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.UpdateEntity(ctx, id, in.Body)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "deleteEntity", Method: http.MethodDelete, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.DeleteEntity(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "search", Method: http.MethodGet, Path: "/api/v1/search"},
		func(ctx context.Context, in *struct {
			Q     string `query:"q"`
			Type  string `query:"type"`
			Limit int    `query:"limit"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				types = strings.Split(in.Type, ",")
			}
			res, err := s.svc.Search(ctx, in.Q, types, in.Limit)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "linkEntities", Method: http.MethodPost, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			Body struct {
				SourceID string `json:"source_id"`
				TargetID string `json:"target_id"`
				Type     string `json:"type,omitempty"`
				Label    string `json:"label,omitempty"`
			}
		}) (*struct{}, error) {
			src, err := domain.ParseID("source_id", in.Body.SourceID)
			if err != nil {
				return nil, mapErr(err)
			}
			dst, err := domain.ParseID("target_id", in.Body.TargetID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.LinkEntities(ctx, src, dst, in.Body.Type, in.Body.Label))
		})

	huma.Register(api, huma.Operation{OperationID: "unlinkEntities", Method: http.MethodDelete, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			SourceID string `query:"source_id"`
			TargetID string `query:"target_id"`
			Type     string `query:"type"`
		}) (*struct{}, error) {
			src, err := domain.ParseID("source_id", in.SourceID)
			if err != nil {
				return nil, mapErr(err)
			}
			dst, err := domain.ParseID("target_id", in.TargetID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.UnlinkEntities(ctx, src, dst, in.Type))
		})

	huma.Register(api, huma.Operation{OperationID: "listActivity", Method: http.MethodGet, Path: "/api/v1/activity"},
		func(ctx context.Context, in *struct {
			EntityID string `query:"entity_id"`
			Action   string `query:"action" enum:"created,updated,deleted" doc:"Only changes of this kind that haven't been undone."`
			Limit    int    `query:"limit"`
			Offset   int    `query:"offset"`
		}) (*struct{ Body []domain.Activity }, error) {
			eid, err := domain.ParseOptionalID("entity_id", in.EntityID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListActivity(ctx, eid, in.Action, in.Limit, in.Offset)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.Activity }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "undoActivity", Method: http.MethodPost, Path: "/api/v1/activity/{id}/undo"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.UndoActivity(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "startUpload", Method: http.MethodPost, Path: "/api/v1/uploads"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name     string `json:"name"`
				Mime     string `json:"mime,omitempty"`
				Size     int64  `json:"size"`
				FolderID string `json:"folder_id,omitempty"`
			}
		}) (*struct {
			Body struct {
				ID        uuid.UUID `json:"id"`
				ChunkSize int       `json:"chunk_size"`
			}
		}, error) {
			fid, err := domain.ParseOptionalID("folder_id", in.Body.FolderID)
			if err != nil {
				return nil, mapErr(err)
			}
			u, err := s.svc.StartUpload(ctx, in.Body.Name, in.Body.Mime, in.Body.Size, fid)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					ID        uuid.UUID `json:"id"`
					ChunkSize int       `json:"chunk_size"`
				}
			}{}
			out.Body.ID = u.ID
			out.Body.ChunkSize = u.ChunkSize
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "finishUpload", Method: http.MethodPost, Path: "/api/v1/uploads/{id}/finish"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Entity    *domain.Entity `json:"entity"`
				Duplicate bool           `json:"duplicate"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			ent, dup, err := s.svc.FinishUpload(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Entity    *domain.Entity `json:"entity"`
					Duplicate bool           `json:"duplicate"`
				}
			}{}
			out.Body.Entity = ent
			out.Body.Duplicate = dup
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "abortUpload", Method: http.MethodDelete, Path: "/api/v1/uploads/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.AbortUpload(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "listSchedule", Method: http.MethodGet, Path: "/api/v1/schedule"},
		func(ctx context.Context, in *struct {
			From string `query:"from"`
			To   string `query:"to"`
			TZ   string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*struct{ Body []service.ScheduleItem }, error) {
			res, err := s.svc.ListSchedule(ctx, in.From, in.To, in.TZ)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.ScheduleItem }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "completeTask", Method: http.MethodPost, Path: "/api/v1/tasks/{id}/complete"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Done bool `json:"done"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.CompleteTask(ctx, id, in.Body.Done)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "searchCatalog", Method: http.MethodGet, Path: "/api/v1/catalog/search"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
			Q    string `query:"q"`
		}) (*struct{ Body []catalog.Result }, error) {
			res, err := s.svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Q)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []catalog.Result }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "addTitle", Method: http.MethodPost, Path: "/api/v1/catalog/add"},
		func(ctx context.Context, in *struct {
			Body struct {
				Kind       string `json:"kind"`
				ProviderID string `json:"provider_id"`
				Status     string `json:"status,omitempty"`
			}
		}) (*struct {
			Body struct {
				Entity  *domain.Entity `json:"entity"`
				Existed bool           `json:"existed"`
			}
		}, error) {
			e, existed, err := s.svc.AddTitle(ctx, catalog.Kind(in.Body.Kind), in.Body.ProviderID, in.Body.Status)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Entity  *domain.Entity `json:"entity"`
					Existed bool           `json:"existed"`
				}
			}{}
			out.Body.Entity = e
			out.Body.Existed = existed
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "refreshPodcast", Method: http.MethodPost, Path: "/api/v1/podcasts/{id}/refresh"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Added int `json:"added"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			added, err := s.svc.RefreshPodcast(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Added int `json:"added"`
				}
			}{}
			out.Body.Added = added
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "toggleEpisode", Method: http.MethodPost, Path: "/api/v1/episodes/{id}/done"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Done bool `json:"done"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.SetEpisodeDone(ctx, id, in.Body.Done)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "getArticleCopy", Method: http.MethodGet, Path: "/api/v1/articles/{id}/copy"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				HTML string `json:"html"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			html, err := s.svc.GetArticleCopy(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					HTML string `json:"html"`
				}
			}{}
			out.Body.HTML = html
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "setPlaylistTracks", Method: http.MethodPut, Path: "/api/v1/playlists/{id}/tracks"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				TrackIDs []string `json:"track_ids"`
			}
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			var tids []uuid.UUID
			for _, raw := range in.Body.TrackIDs {
				tid, err := domain.ParseID("track_ids", raw)
				if err != nil {
					return nil, mapErr(err)
				}
				tids = append(tids, tid)
			}
			return &struct{}{}, mapErr(s.svc.SetPlaylistTracks(ctx, id, tids))
		})

	huma.Register(api, huma.Operation{OperationID: "listSeries", Method: http.MethodGet, Path: "/api/v1/series"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
		}) (*struct{ Body []service.SeriesView }, error) {
			res, err := s.svc.ListSeries(ctx, in.Kind)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.SeriesView }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "getSeries", Method: http.MethodGet, Path: "/api/v1/series/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.SeriesDetail }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.GetSeries(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.SeriesDetail }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "setSeriesItems", Method: http.MethodPut, Path: "/api/v1/series/{id}/items"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Items []struct {
					ID       string   `json:"id"`
					Position *float64 `json:"position,omitempty"`
					Label    string   `json:"label,omitempty"`
				} `json:"items"`
			}
		}) (*struct{ Body *service.SeriesDetail }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			entries := make([]service.SeriesEntryInput, 0, len(in.Body.Items))
			for _, it := range in.Body.Items {
				tid, err := domain.ParseID("items", it.ID)
				if err != nil {
					return nil, mapErr(err)
				}
				entries = append(entries, service.SeriesEntryInput{
					ID:       tid,
					Position: it.Position,
					Label:    it.Label,
				})
			}
			res, err := s.svc.SetSeriesItems(ctx, id, entries)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.SeriesDetail }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "entitySeries", Method: http.MethodGet, Path: "/api/v1/entities/{id}/series"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body []service.ItemSeriesContext }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.EntitySeries(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.ItemSeriesContext }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "moneySummary", Method: http.MethodGet, Path: "/api/v1/money/summary"},
		func(ctx context.Context, in *struct {
			Month string `query:"month"`
		}) (*struct{ Body *service.MoneySummary }, error) {
			res, err := s.svc.MoneySummary(ctx, in.Month)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.MoneySummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "trainingSummary", Method: http.MethodGet, Path: "/api/v1/training/summary"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body *service.TrainingSummary }, error) {
			res, err := s.svc.TrainingSummary(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.TrainingSummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "searchExercises", Method: http.MethodGet, Path: "/api/v1/training/exercises"},
		func(ctx context.Context, in *struct {
			Q     string `query:"q"`
			Limit int    `query:"limit"`
		}) (*struct{ Body []exercise.Exercise }, error) {
			if _, ok := domain.PrincipalFrom(ctx); !ok {
				return nil, huma.Error401Unauthorized("unauthorized")
			}
			lim := in.Limit
			if lim <= 0 {
				lim = 30
			}
			return &struct{ Body []exercise.Exercise }{Body: s.svc.SearchExercises(in.Q, lim)}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "getSettings", Method: http.MethodGet, Path: "/api/v1/settings"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]any }, error) {
			res, err := s.svc.GetSettings(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			res["version"] = Version
			return &struct{ Body map[string]any }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "updateSetting", Method: http.MethodPatch, Path: "/api/v1/settings"},
		func(ctx context.Context, in *struct {
			Body struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.UpdateSetting(ctx, in.Body.Key, in.Body.Value))
		})

	huma.Register(api, huma.Operation{OperationID: "listDevices", Method: http.MethodGet, Path: "/api/v1/devices"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.DeviceStatus }, error) {
			res, err := s.svc.ListDevices(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.DeviceStatus }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "registerDevice", Method: http.MethodPost, Path: "/api/v1/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Name     string `json:"name"`
				Platform string `json:"platform,omitempty"`
				Version  string `json:"version,omitempty"`
			}
		}) (*struct {
			Body struct {
				Token  string        `json:"token"`
				Device *store.Device `json:"device"`
			}
		}, error) {
			tok, dev, err := s.svc.RegisterDevice(ctx, in.Body.Name, in.Body.Platform, in.Body.Version)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Token  string        `json:"token"`
					Device *store.Device `json:"device"`
				}
			}{}
			out.Body.Token = tok
			out.Body.Device = dev
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "removeDevice", Method: http.MethodDelete, Path: "/api/v1/devices/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RemoveDevice(ctx, id))
		})

	huma.Register(api, huma.Operation{OperationID: "listNotifications", Method: http.MethodGet, Path: "/api/v1/notifications"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.Notification }, error) {
			if _, ok := domain.PrincipalFrom(ctx); !ok {
				return nil, huma.Error401Unauthorized("unauthorized")
			}
			res, err := s.svc.Store().Q().ListNotifications(ctx, 50)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []store.Notification }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "readNotifications", Method: http.MethodPost, Path: "/api/v1/notifications/read"},
		func(ctx context.Context, in *struct {
			Body struct {
				IDs []string `json:"ids,omitempty"`
			}
		}) (*struct{}, error) {
			ids := make([]uuid.UUID, 0, len(in.Body.IDs))
			for _, raw := range in.Body.IDs {
				id, err := domain.ParseID("ids", raw)
				if err != nil {
					return nil, mapErr(err)
				}
				ids = append(ids, id)
			}
			return &struct{}{}, mapErr(s.svc.MarkNotificationsRead(ctx, ids))
		})

	huma.Register(api, huma.Operation{OperationID: "registerPushDevice", Method: http.MethodPost, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
				Name  string `json:"name,omitempty" maxLength:"200"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.RegisterPushDevice(ctx, in.Body.Token, in.Body.Name))
		})

	huma.Register(api, huma.Operation{OperationID: "unregisterPushDevice", Method: http.MethodDelete, Path: "/api/v1/push/devices"},
		func(ctx context.Context, in *struct {
			Body struct {
				Token string `json:"token" minLength:"1" maxLength:"4096"`
			}
		}) (*struct{}, error) {
			return &struct{}{}, mapErr(s.svc.UnregisterPushDevice(ctx, in.Body.Token))
		})

	huma.Register(api, huma.Operation{OperationID: "entityLinks", Method: http.MethodGet, Path: "/api/v1/entities/{id}/links"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.EntityLinks }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.EntityLinks(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.EntityLinks }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listTrash", Method: http.MethodGet, Path: "/api/v1/trash"},
		func(ctx context.Context, in *struct {
			Type   string `query:"type"`
			Limit  int    `query:"limit"`
			Offset int    `query:"offset"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				for _, t := range strings.Split(in.Type, ",") {
					if v := strings.TrimSpace(t); v != "" {
						types = append(types, v)
					}
				}
			}
			res, err := s.svc.ListTrash(ctx, types, in.Limit, in.Offset)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "restoreTrash", Method: http.MethodPost, Path: "/api/v1/trash/{id}/restore"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.RestoreEntity(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listPhotos", Method: http.MethodGet, Path: "/api/v1/photos"},
		func(ctx context.Context, in *struct {
			AlbumID   string `query:"album_id"`
			Loose     bool   `query:"loose"`
			Favourite bool   `query:"favourite"`
			Year      int    `query:"year"`
			Cursor    string `query:"cursor"`
			Limit     int    `query:"limit"`
		}) (*struct{ Body *service.PhotosPage }, error) {
			aid, err := domain.ParseOptionalID("album_id", in.AlbumID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListPhotos(ctx, service.PhotosQuery{
				AlbumID: aid, Loose: in.Loose, Favourite: in.Favourite, Year: in.Year, Cursor: in.Cursor, Limit: in.Limit,
			})
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.PhotosPage }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "photosOnThisDay", Method: http.MethodGet, Path: "/api/v1/photos/on-this-day"},
		func(ctx context.Context, in *struct {
			TZ string `query:"tz"`
		}) (*struct{ Body []service.PhotoItem }, error) {
			res, err := s.svc.PhotosOnThisDay(ctx, in.TZ)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.PhotoItem }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listPhotoDuplicates", Method: http.MethodGet, Path: "/api/v1/photos/duplicates"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.PhotoDuplicateGroup }, error) {
			res, err := s.svc.ListPhotoDuplicates(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.PhotoDuplicateGroup }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "rotatePhoto", Method: http.MethodPost, Path: "/api/v1/photos/{id}/rotate"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Degrees int `json:"degrees"`
			}
		}) (*struct{ Body *service.PhotoItem }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.RotatePhoto(ctx, id, in.Body.Degrees)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.PhotoItem }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "refreshMedia", Method: http.MethodPost, Path: "/api/v1/media/{id}/refresh"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.RefreshResult }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.RefreshTitle(ctx, id, true)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.RefreshResult }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "mediaUpNext", Method: http.MethodGet, Path: "/api/v1/media/up-next"},
		func(ctx context.Context, in *struct {
			Titles bool `query:"titles" doc:"Also return the next title to start in each started series."`
		}) (*struct{ Body []service.UpNextItem }, error) {
			res, err := s.svc.UpNext(ctx, in.Titles)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.UpNextItem }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "showProgress", Method: http.MethodGet, Path: "/api/v1/media/{id}/progress"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.ShowProgressSummary }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ShowProgress(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.ShowProgressSummary }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listBookEditions", Method: http.MethodGet, Path: "/api/v1/books/{id}/editions"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body []catalog.Edition }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListBookEditions(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []catalog.Edition }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "setBookEdition", Method: http.MethodPost, Path: "/api/v1/books/{id}/edition"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				EditionID string `json:"edition_id"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.SetBookEdition(ctx, id, in.Body.EditionID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: res}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "recordMusicListen", Method: http.MethodPost, Path: "/api/v1/music/listens"},
		func(ctx context.Context, in *struct {
			Body struct {
				TrackID   string  `json:"track_id"`
				DurationS float64 `json:"duration_s,omitempty"`
			}
		}) (*struct{}, error) {
			tid, err := domain.ParseID("track_id", in.Body.TrackID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RecordListen(ctx, tid, in.Body.DurationS))
		})

	huma.Register(api, huma.Operation{OperationID: "musicStats", Method: http.MethodGet, Path: "/api/v1/music/stats"},
		func(ctx context.Context, in *struct {
			Days int `query:"days"`
		}) (*struct{ Body *service.MusicStatsSummary }, error) {
			res, err := s.svc.MusicStats(ctx, in.Days)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.MusicStatsSummary }{Body: res}, nil
		})
}

func (s *Server) makeCookie(token string) http.Cookie {
	secure := strings.HasPrefix(s.svc.Config().PublicURL, "https://")
	return http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	}
}
