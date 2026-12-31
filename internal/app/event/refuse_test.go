package event

import "testing"

func TestRefuse(t *testing.T) {
	login, early, block := &PlayerLogin{}, &AsyncPlayerPreLogin{}, &BlockBreak{}
	for _, e := range []Event{login, early, block, &PlayerJoin{}} {
		Refuse(e)
	}
	spawn, drops := &ItemSpawn{}, &BlockDrops{}
	Refuse(spawn)
	Refuse(drops)
	if spawn.Cancelled || drops.Cancelled {
		t.Error("things vanish because nobody could see them")
	}
	if !block.Cancelled || login.Result != kickOther || login.Kick != unavailable || early.Result != kickOther || early.Kick != unavailable {
		t.Fatalf("%+v %+v %+v", login, early, block)
	}
}
