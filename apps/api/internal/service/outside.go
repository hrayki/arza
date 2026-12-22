package service

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/netguard"
)

func outside(err error) error {
	var request *url.Error
	var syntax *json.SyntaxError
	var shape *json.UnmarshalTypeError
	switch {
	case err == nil, domain.ReasonOf(err) != domain.Unexpected, errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, netguard.ErrPrivate):
		return domain.Refuse(domain.OutsideFailed, "that address is private or local, and this server only fetches public ones")
	case errors.As(err, &request):
		where := request.URL
		if u, bad := url.Parse(request.URL); bad == nil && u.Host != "" {
			where = u.Host
		}
		if request.Timeout() {
			return domain.Refuse(domain.OutsideFailed, "%s took too long to answer", where)
		}
		return domain.Refuse(domain.OutsideFailed, "couldn't reach %s", where)
	case errors.As(err, &syntax), errors.As(err, &shape):
		return domain.Refuse(domain.OutsideFailed, "the catalog answered in a way Arza doesn't understand")
	}
	return domain.Refuse(domain.OutsideFailed, "%s", err)
}

func unreadable(field string, err error) error {
	var disk *fs.PathError
	if domain.ReasonOf(err) != domain.Unexpected || errors.As(err, &disk) || errors.Is(err, context.Canceled) {
		return err
	}
	return domain.Invalid(field, "%s", err)
}
