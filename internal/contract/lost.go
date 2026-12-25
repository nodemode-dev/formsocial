package contract

import (
	"errors"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
)

func Watch(req *http.Request) (*http.Request, func() bool) {
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { sent.Store(true) }}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), sent.Load
}

type unanswered struct{ error }

func (u unanswered) Unwrap() error { return u.error }

func Unanswered(err error) error { return unanswered{err} }

func IsUnanswered(err error) bool {
	var u unanswered
	return errors.As(err, &u)
}

func LostPost(platform, what string) error {
	return errors.New(platform + " " + what + ". " + MayHavePosted)
}
