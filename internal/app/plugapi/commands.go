package plugapi

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const vanillaSpace = "minecraft:"

// trusted is a sender whose right to use one command was checked by the plugins.
type trusted struct {
	cmds.Sender
	granted string
}

func (t trusted) May(level int, permission string) bool {
	return permission == t.granted && permission != "" || t.Sender.May(level, permission)
}

// ServerDispatch runs a command of the core after the plugins have checked the permission for it.
func (o ops) ServerDispatch(sender int32, line string) (bool, error) {
	g := &o.api.game
	outside := func(line string) (bool, error) { return o.api.opt.Host().Command(sender, line) }
	if who, ok := o.api.guests.find(sender).(*machinist); ok {
		return who.run(g.Commands, line, outside), nil
	}
	if sender <= firstBlock {
		return false, ErrGone
	}
	if sender <= console {
		src := g.Commands.ConsoleSource(false)
		if who := o.api.guests.find(sender); who != nil {
			src.Sender, src.Quiet = who, g.QuietRemote
		}
		src.Outside = outside
		_, ok := g.Commands.Run(src, line)
		return ok, nil
	}
	_, s, err := o.api.player(sender)
	if err != nil {
		return false, err
	}
	src, err := o.api.trust(s, line)
	if err != nil {
		return false, err
	}
	src.Outside = outside
	_, ok := g.Commands.Run(src, line)
	return ok, nil
}

// listener keeps what a command says to a sender that a plugin has made.
type listener struct{ heard []text.Text }

func (*listener) May(int, string) bool { return true }
func (*listener) Name() text.Text      { return text.Plain("Server") }
func (l *listener) Send(m text.Text)   { l.heard = append(l.heard, m) }

// ServerAsk runs a line like the console, but only whoever asks hears of it.
func (o ops) ServerAsk(line string) (Heard, error) {
	g, who := &o.api.game, &listener{}
	src := g.Commands.ConsoleSource(false)
	src.Sender, src.Quiet = who, true
	src.Outside = func(line string) (bool, error) { return o.api.opt.Host().Command(console, line) }
	_, ok := g.Commands.Run(src, line)
	return Heard{Ok: ok, Texts: who.heard}, nil
}

// TextResolve does nothing to a text without anything to replace.
func (o ops) TextResolve(t text.Text, as int32) (text.Text, error) {
	e, err := o.api.optional(as)
	if err != nil {
		return t, err
	}
	l := (*o.api.levels.Load())[0]
	if e != nil {
		l = o.api.game.Entities.Level(e)
	}
	return text.Text{Value: o.api.game.Commands.Resolve(t.Value, e, l)}, nil
}

func (a *API) trust(s *session.Player, line string) (*cmds.Source, error) {
	p, ok := a.game.Crowd.Of(s.Body())
	if !ok {
		return nil, ErrGone
	}
	src := cmds.PlayerSource(p, s.Level())
	src.Sender = trusted{p, a.permissions()[labelOf(line)]}
	return src, nil
}

// labelOf returns the name of the command in a line, without slash and namespace.
func labelOf(line string) string {
	label, _, _ := strings.Cut(strings.TrimPrefix(line, "/"), " ")
	if _, bare, ok := strings.Cut(label, ":"); ok {
		return bare
	}
	return label
}

// lister sees all commands and takes down what those ask for that not everybody may use.
type lister struct {
	cmds.Sender
	asked []string
}

func (l *lister) May(level int, permission string) bool {
	if level > command.Everyone {
		l.asked = append(l.asked, permission)
	}
	return true
}

type outsider struct{ cmds.Sender }

func (outsider) May(level int, _ string) bool { return level <= command.Everyone }

// permissions returns what the commands of the core ask for, by name. It is empty for what everybody may use.
func (a *API) permissions() map[string]string {
	if a.rights != nil {
		return a.rights
	}
	free := map[string]bool{}
	for _, name := range a.game.Commands.Names(outsider{}) {
		free[name] = true
	}
	a.rights = map[string]string{}
	all, next := &lister{}, 0
	for _, name := range a.game.Commands.Names(all) {
		permission := ""
		if !free[name] {
			permission = all.asked[next]
			next++
		}
		space, bare, _ := strings.Cut(name, ":")
		if _, taken := a.rights[bare]; !taken || space+":" != vanillaSpace { // commands of Gopher win
			a.rights[bare] = permission
		}
	}
	return a.rights
}

func (o ops) ServerCommands() ([]CoreCommand, error) {
	rights := o.api.permissions()
	list := make([]CoreCommand, 0, len(rights))
	for _, name := range slices.Sorted(maps.Keys(rights)) {
		list = append(list, CoreCommand{Name: name, About: "A command of the server", Permission: rights[name]})
	}
	return list, nil
}

// Commands puts the plugins between the players and the commands of the core. The tree of own goes to players for whom the
// plugins have none.
func (a *API) Commands(own session.Commands) session.Commands { return crossing{a, own} }

type crossing struct {
	*API
	own session.Commands
}

func (c crossing) Run(p *session.Player, line string) {
	id := c.meet(p).id
	switch known, err := c.opt.Host().Command(id, line); {
	case err != nil:
		c.log.Warnf("The plugins did not run /%s for %s: %v", line, p.Login(), err)
	case !known && c.peers.find(id) != nil:
		c.unknown(id, line, p.Send)
	}
}

// unknown answers a line that is nobody's command.
func (a *API) unknown(sender int32, line string, say func(text.Text)) {
	mistake := command.Error{Key: "command.unknown.command", Line: strings.TrimPrefix(line, "/")}
	where, _ := mistake.Context()
	message := text.Text{Value: mistake.Text().Value.(*nbt.Compound).Put("color", "red").
		Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("text", "\n"), where.Value))}
	if own := a.game.Unknown; own != nil {
		message = *own
	}
	e := event.UnknownCommand{Sender: sender, Line: line}
	if message.Value != "" {
		e.Message = &message
	}
	if a.bus.Wants(event.KindUnknownCommand) {
		a.bus.Fire(&e)
	}
	if e.Message != nil {
		say(*e.Message)
	}
}

// Suggest asks whoever the command belongs to.
func (c crossing) Suggest(p *session.Player, line string) (start int, list []out.Suggestion) {
	x := c.meet(p)
	bare := strings.TrimPrefix(line, "/")
	label, _, typed := strings.Cut(bare, " ")
	if typed && x.core[label] {
		if src, err := c.trust(p, bare); err == nil {
			return c.game.Commands.Suggest(src, line)
		}
	}
	found, err := c.opt.Host().Complete(x.id, bare)
	if err != nil {
		return 0, nil
	}
	list = make([]out.Suggestion, len(found))
	for i, s := range found {
		list[i].Text = s
	}
	word := line[:strings.LastIndexByte(line, ' ')+1]
	if word == "" && len(bare) < len(line) {
		word = "/"
	}
	return text.Units(word), list
}

// ConsoleRun runs a line that was typed into the console.
func (a *API) ConsoleRun(line string) {
	a.run(console, line, a.game.Commands.Console().Send)
}

func (a *API) run(sender int32, line string, say func(text.Text)) {
	switch known, err := a.opt.Host().Command(sender, line); {
	case err != nil:
		a.log.Warnf("The plugins did not run the command: %v", err)
		if sender != console {
			say(text.Plain("The plugins did not run the command"))
		}
	case !known:
		a.unknown(sender, line, say)
	}
}

// ConsoleComplete returns whole lines.
func (a *API) ConsoleComplete(line string) []string {
	bare := strings.TrimPrefix(line, "/")
	found, err := a.opt.Host().Complete(console, bare)
	if err != nil {
		return nil
	}
	before := line[:strings.LastIndexByte(line, ' ')+1]
	for i := range found {
		found[i] = before + found[i]
	}
	return found
}

// PlayerSendCommands sends the commands at the end of the tick, however often it is asked for.
func (o ops) PlayerSendCommands(id int32) error {
	if o.api.peers.find(id) == nil {
		return ErrGone
	}
	o.api.peers.outdate(id)
	return nil
}

// treeTime is how long a tick may take for commands. A change of the rights of everybody can ask for thousands of trees at once.
const treeTime = 5 * time.Millisecond

func (a *API) sendTrees() {
	start := a.opt.Now()
	list := a.peers.outdated()
	for i, id := range list {
		if i > 0 && a.opt.Now()-start >= treeTime {
			a.peers.postpone(list[i:]) // the next tick goes on with them
			return
		}
		if p := a.peers.find(id); p != nil {
			if tree, _ := a.treeFor(p); tree != nil {
				p.Viewer().Send(tree)
			}
		}
	}
}

// Tree returns nil while plugins change the commands. They follow at the end of a tick.
func (c crossing) Tree(p *session.Player) *out.Commands {
	x := c.meet(p)
	if x.drafting {
		c.peers.outdate(x.id)
		return nil
	}
	tree, answered := c.treeFor(x)
	if !answered {
		return c.own.Tree(p)
	}
	return tree
}

// Bits of Node.flags, as on the wire.
const (
	nodeRuns       = 4
	nodeAsksServer = 16
	nodeRestricted = 32
)

// The bits that the wire leaves free say what plugins have done to a command, or at the root, with nodeHidden, that they are still at it.
const (
	nodeMarks  = nodeHidden | nodeAsItIs
	nodeHidden = 64                      // it is not shown
	nodeAsItIs = 128                     // its arguments are those of the plugins, also when it is one of the core
	nodeOnTop  = nodeHidden | nodeAsItIs // what is below it comes on top of what the core knows
)

// treeFor returns all commands a player may use, and whether the plugins answer at all. The tree is nil when they need more time, and is asked for again
// then. The plugins know a command of the core only by name, so that its arguments come from here.
func (a *API) treeFor(p *peer) (tree *out.Commands, answered bool) {
	nodes, err := a.opt.Host().Tree(p.id)
	later := err == nil && len(nodes) > 0 && nodes[0].Flags&nodeMarks == nodeHidden
	a.peers.drafts(p.id, later)
	if later {
		return nil, true
	}
	if err != nil || len(nodes) == 0 {
		return nil, false
	}
	if !connected(nodes) {
		a.log.Errorf("The plugins have sent commands for %s that lead nowhere", p.Login())
		return nil, false
	}
	tree = &out.Commands{Nodes: make([]out.CommandNode, len(nodes))}
	for i, n := range nodes {
		tree.Nodes[i] = nodeOf(n)
	}
	p.core = coreNames(tree)
	marks := func(i int32) uint8 { return nodes[i].Flags & nodeMarks }
	tree.Nodes[0].Children = slices.DeleteFunc(tree.Nodes[0].Children, func(i int32) bool { return marks(i) == nodeHidden })
	if _, ok := a.game.Crowd.Of(p.Body()); ok {
		graft(tree, a.game.Commands.Whole(), p.core, marks)
	}
	tree.Nodes[0].Children = a.offered(p, tree, tree.Nodes[0].Children)
	return pruned(tree), true
}

// pruned returns a tree without the nodes that nothing leads to, so that a client cannot read of commands that are hidden from it.
func pruned(tree *out.Commands) *out.Commands {
	places, order := make([]int32, len(tree.Nodes)), []int32{0} // places are where nodes go, one more than that, and 0 for nowhere yet
	places[0] = 1
	reach := func(i int32) int32 {
		if i < 0 {
			return i
		}
		if places[i] == 0 {
			order = append(order, i)
			places[i] = int32(len(order))
		}
		return places[i] - 1
	}
	left := &out.Commands{}
	for k := 0; k < len(order); k++ {
		n := tree.Nodes[order[k]]
		children := make([]int32, len(n.Children))
		for j, i := range n.Children {
			children[j] = reach(i)
		}
		n.Children, n.Redirect = children, reach(n.Redirect)
		left.Nodes = append(left.Nodes, n)
	}
	return left
}

// connected reports whether everything in a tree leads to a node that exists.
func connected(nodes []Node) bool {
	for _, n := range nodes {
		if int(n.Redirect) >= len(nodes) || slices.ContainsFunc(n.Children, func(i int32) bool { return i < 0 || int(i) >= len(nodes) }) {
			return false
		}
	}
	return true
}

func nodeOf(n Node) out.CommandNode {
	x := out.CommandNode{Kind: n.Kind, Name: n.Name, Executable: n.Flags&nodeRuns != 0, Restricted: n.Flags&nodeRestricted != 0,
		AskServer: n.Flags&nodeAsksServer != 0, Children: n.Children, Redirect: n.Redirect, Literals: n.Literals}
	if n.Parser != "" {
		x.Parser = out.Parser{Type: key.Key(n.Parser), Min: n.Min, Max: n.Max}
		if len(n.Extra) > 0 && n.Extra[0] >= '0' && n.Extra[0] <= '9' {
			x.Parser.Flags = n.Extra[0] - '0'
		} else {
			x.Parser.Registry = key.Key(n.Extra)
		}
	}
	return x
}

// coreNames finds the names that stand for commands of the core. Plugins enter every command with their own prefix as
// well, so that a short name without any other prefix is not theirs.
func coreNames(tree *out.Commands) map[string]bool {
	names, taken := map[string]bool{}, map[string]bool{}
	each := func(f func(space, name string)) {
		for _, i := range tree.Nodes[0].Children {
			space, name, ok := strings.Cut(tree.Nodes[i].Name, ":")
			if !ok {
				space, name = "", space
			}
			f(space, name)
		}
	}
	each(func(space, name string) { taken[name] = taken[name] || space != "" && space+":" != vanillaSpace })
	each(func(space, name string) {
		if space+":" == vanillaSpace {
			names[vanillaSpace+name] = true
			names[name] = !taken[name]
		}
	})
	return names
}

// graft gives the commands of the core in a tree the arguments they have in the tree of the core, as far as plugins leave that open.
func graft(tree, own *out.Commands, core map[string]bool, marks func(int32) uint8) {
	at := map[string]int32{}
	for _, i := range own.Nodes[0].Children {
		at[own.Nodes[i].Name] = i
	}
	moved := map[int32]int32{0: 0} // whatever leads back to the start
	var move func(int32) int32
	move = func(i int32) int32 {
		if i < 0 {
			return i
		}
		if to, ok := moved[i]; ok {
			return to
		}
		n, to := own.Nodes[i], int32(len(tree.Nodes))
		moved[i] = to
		tree.Nodes = append(tree.Nodes, n)
		n.Children = make([]int32, len(n.Children))
		for k, child := range own.Nodes[i].Children {
			n.Children[k] = move(child)
		}
		n.Redirect = move(n.Redirect)
		tree.Nodes[to] = n
		return to
	}
	children := make([]int32, len(tree.Nodes[0].Children))
	for k, i := range tree.Nodes[0].Children {
		children[k] = i
		if name := tree.Nodes[i].Name; core[name] && marks(i) != nodeAsItIs {
			if from, ok := at[name]; ok {
				if children[k] = move(from); marks(i) == nodeOnTop {
					widen(tree, children[k], tree.Nodes[i].Children)
				}
			}
		}
	}
	tree.Nodes[0].Children = children
}

// widen puts more below a node, in place of what has the same name there.
func widen(tree *out.Commands, at int32, more []int32) {
	n := &tree.Nodes[at]
	below := n.Children
	if n.Redirect >= 0 { // no node has both
		below, n.Redirect = tree.Nodes[n.Redirect].Children, -1
	}
	n.Children = slices.Concat(slices.DeleteFunc(slices.Clone(below), func(i int32) bool {
		return slices.ContainsFunc(more, func(k int32) bool { return tree.Nodes[k].Name == tree.Nodes[i].Name })
	}), more)
}

// offered lets plugins take commands out of what a client is told.
func (a *API) offered(p *peer, tree *out.Commands, children []int32) []int32 {
	if !a.bus.Wants(event.KindPlayerCommandSend) {
		return children
	}
	x := event.PlayerCommandSend{P: p.id}
	for _, i := range children {
		x.Names = append(x.Names, tree.Nodes[i].Name)
	}
	a.bus.Fire(&x)
	left := map[string]bool{}
	for _, name := range x.Names {
		left[name] = true
	}
	kept := make([]int32, 0, len(children))
	for _, i := range children {
		if left[tree.Nodes[i].Name] {
			kept = append(kept, i)
		}
	}
	return kept
}

// Reconfigure changes who reads what senders from outside do, the answer to a command that nobody knows and the level of new operators.
func (a *API) Reconfigure(quietRemote bool, unknown *text.Text, opLevel int) {
	a.game.OpLevel = opLevel
	a.game.QuietRemote, a.game.Unknown = quietRemote, unknown
}
