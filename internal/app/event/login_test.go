package event

import "testing"

func TestDeniedLogins(t *testing.T) {
	login, early := &PlayerLogin{}, &AsyncPlayerPreLogin{}
	for _, e := range []interface{ Deny() }{login, early} {
		e.Deny()
	}
	if login.Result != kickOther || login.Kick != unavailable || early.Result != kickOther || early.Kick != unavailable {
		t.Fatalf("%+v %+v", login, early)
	}
}
