package cmds

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestTeamsInData puts beings into the teams that commands give them, and since 26.3 everything else, too.
func TestTeamsInData(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		run := func(line string) { c.Run(c.ConsoleSource(true), line) }
		for _, name := range []string{"red", "blue"} {
			run("team add " + name)
		}
		of := func(e *entity.Entity) string {
			if x := g.boards.Main().TeamOf(e.UUID.String()); x != nil {
				return x.Name
			}
			return ""
		}
		newest := func() *entity.Entity {
			all := g.levels[0].Ents.(*store).all
			return all[len(all)-1]
		}
		things := ""
		if g.data.Version.Protocol >= 777 {
			things = "red"
		}
		for _, x := range [][3]string{{"pig", `{Team:"red"}`, "red"}, {"armor_stand", `{Team:"red"}`, "red"}, {"oak_boat", `{Team:"red"}`, things}, {"pig", `{Team:"none"}`, ""}, {"pig", `{Team:5}`, ""}, {"pig", `{}`, ""}} {
			run("summon " + x[0] + " 1 1 1 " + x[1])
			e := newest()
			equal(t, x[0]+" with "+x[1], of(e), x[2])
			equal(t, "what its data still have", e.Extra.Has("Team"), false)
		}
		pig := newest()
		for _, x := range [][2]string{{`{Team:"blue"}`, "blue"}, {`{Team:"none"}`, "blue"}, {`{Silent:1b}`, "blue"}, {`{Team:"red"}`, "red"}} {
			run("data merge entity " + pig.UUID.String() + " " + x[0])
			equal(t, "a pig told "+x[0], of(pig), x[1])
			equal(t, "what its data still have", pig.Extra.Has("Team"), false)
		}
		run("summon pig 1 1 1")
		rider := newest()
		run("summon pig 1 1 1")
		mount := newest()
		mount.Riders = []entity.ID{rider.ID}
		data := nbt.NewCompound().Put("Passengers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("Team", "blue")))
		c.enlist(mount, data)
		equal(t, "the rider", of(rider), "blue")
		equal(t, "the mount", of(mount), "")
		rest, _ := withoutTeams(data).List("Passengers")
		equal(t, "the rider in the rest", rest.Items[0].(*nbt.Compound).Has("Team"), false)
		kept, _ := data.List("Passengers")
		equal(t, "the rider in the data of the command", kept.Items[0].(*nbt.Compound).Has("Team"), true)
	})
}
