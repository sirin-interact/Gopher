package codec

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// goodDialogs and badDialogs are what the game itself takes and refuses.
var goodDialogs = []string{
	`{type:'notice',title:'t'}`,
	`{type:'notice',title:'t',action:{label:'x',width:1}}`,
	`{type:'notice',title:'t',action:{label:'x',width:1024,tooltip:'t'}}`,
	`{type:'notice',title:'t',body:[]}`,
	`{type:'notice',title:'t',body:{type:'plain_message',contents:'c'}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'}}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},description:'d'}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},description:{contents:'d',width:3}}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},width:256,height:256}}`,
	`{type:'notice',title:'t',can_close_with_escape:0}`,
	`{type:'notice',title:'t',can_close_with_escape:2}`,
	`{type:'notice',title:'t',pause:0b,after_action:'none'}`,
	`{type:'notice',title:'t',after_action:'wait_for_response'}`,
	`{type:'notice',title:'t',unknown:1}`,
	`{type:'notice',title:'t',inputs:[]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'A_1',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',label_visible:0b,multiline:{}}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',multiline:{height:512,max_lines:1}}]}`,
	`{type:'notice',title:'t',inputs:[{type:'boolean',key:'a',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:['a']}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:['a','a']}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:1,end:0}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1,initial:1,step:3,label_format:'x %s'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l'},{type:'text',key:'a',label:'l'}]}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'run_command',command:'/help'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'run_command',command:''}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'open_url',url:'https://a.b'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'suggest_command',command:'x'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'change_page',page:1}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'copy_to_clipboard',value:'x'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'custom',id:'a:b'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'custom',id:'a',payload:{a:1}}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'show_dialog',dialog:'server_links'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'show_dialog',dialog:{type:'notice',title:'x'}}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command',template:'/a $(b)'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command',template:'/a $()'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/custom',id:'a'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/custom',id:'a',additions:{a:1}}}}`,
	`{type:'confirmation',title:'t',yes:{label:'b'},no:{label:'b'}}`,
	`{type:'multi_action',title:'t',actions:[{label:'b'}]}`,
	`{type:'multi_action',title:'t',actions:[{label:'b'}],columns:99}`,
	`{type:'server_links',title:'t'}`,
	`{type:'server_links',title:'t',exit_action:{label:'b'},columns:3,button_width:20}`,
	`{type:'dialog_list',title:'t',dialogs:[]}`,
	`{type:'dialog_list',title:'t',dialogs:'server_links'}`,
	`{type:'dialog_list',title:'t',dialogs:'#pause_screen_additions'}`,
	`{type:'dialog_list',title:'t',dialogs:['server_links','quick_actions']}`,
	`{type:'dialog_list',title:'t',dialogs:{type:'notice',title:'t'}}`,
	`{type:'dialog_list',title:'t',dialogs:[{type:'notice',title:'t'},{type:'notice',title:'t'}]}`,
}

var badDialogs = []string{
	`{}`,
	`{type:'no'}`,
	`{type:'notice'}`,
	`{type:'minecraft:notice',title:'t',action:{}}`,
	`{type:'notice',title:'t',action:{label:'x',width:0}}`,
	`{type:'notice',title:'t',action:{label:'x',width:1025}}`,
	`{type:'notice',title:'t',body:'plain'}`,
	`{type:'notice',title:'t',body:['a']}`,
	`{type:'notice',title:'t',body:{type:'plain_message'}}`,
	`{type:'notice',title:'t',body:{type:'plain_message',contents:'c',width:0}}`,
	`{type:'notice',title:'t',body:{type:'plain_message',contents:'c',width:1025}}`,
	`{type:'notice',title:'t',body:{type:'item'}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'air'}}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone',count:100}}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone',count:0}}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},width:257}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},height:0}}`,
	`{type:'notice',title:'t',body:{type:'item',item:{id:'stone'},show_tooltip:'x'}}`,
	`{type:'notice',title:'t',body:{type:'other'}}`,
	`{type:'notice',title:'t',can_close_with_escape:'x'}`,
	`{type:'notice',title:'t',pause:true,after_action:'none'}`,
	`{type:'notice',title:'t',after_action:'none'}`,
	`{type:'notice',title:'t',after_action:'other'}`,
	`{type:'notice',title:'t',external_title:3}`,
	`{type:'notice',title:'t',external_title:[]}`,
	`{type:'notice',title:'t',inputs:[{}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a-b',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a b',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',width:0}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',width:1025}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',initial:'abc',max_length:2}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',max_length:0}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',initial:'123456789012345678901234567890123'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',multiline:{height:0}}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',multiline:{height:513}}]}`,
	`{type:'notice',title:'t',inputs:[{type:'text',key:'a',label:'l',multiline:{max_lines:0}}]}`,
	`{type:'notice',title:'t',inputs:[{type:'boolean',key:'a',label:'l',initial:'x'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'boolean',key:'a',label:'l',on_true:1}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:[]}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:[{id:'a',initial:1b},{id:'b',initial:1b}]}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:[{id:'a',display:3}]}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l'}]}`,
	`{type:'notice',title:'t',inputs:[{type:'single_option',key:'a',label:'l',options:['a'],width:0,label_visible:0b}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1,step:0}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1,step:-1}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1,initial:2}]}`,
	`{type:'notice',title:'t',inputs:[{type:'number_range',key:'a',label:'l',start:0,end:1,label_format:3}]}`,
	`{type:'notice',title:'t',action:{label:'l',action:{}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'no'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'run_command'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'open_url',url:'x'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'open_url',url:'ftp://a.b'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'change_page',page:0}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'custom',id:'A B'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'custom'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'show_dialog',dialog:'nothing'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'show_dialog',dialog:{type:'notice'}}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'show_text',value:'x'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command',template:'/a'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command',template:'/a $(b'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command',template:'/a $(b-c)'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/run_command'}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{type:'dynamic/custom',id:'a',additions:3}}}`,
	`{type:'notice',title:'t',action:{label:'l',action:{action:'run_command',command:'/help'}}}`,
	`{type:'confirmation',title:'t'}`,
	`{type:'confirmation',title:'t',yes:{label:'b'}}`,
	`{type:'multi_action',title:'t'}`,
	`{type:'multi_action',title:'t',actions:[]}`,
	`{type:'multi_action',title:'t',actions:[{label:'b'}],columns:0}`,
	`{type:'multi_action',title:'t',actions:[{label:'b'}],exit_action:{}}`,
	`{type:'multi_action',title:'t',actions:{label:'b'}}`,
	`{type:'server_links',title:'t',columns:0}`,
	`{type:'server_links',title:'t',button_width:0}`,
	`{type:'server_links',title:'t',button_width:1025}`,
	`{type:'dialog_list',title:'t'}`,
	`{type:'dialog_list',title:'t',dialogs:'#nothing'}`,
	`{type:'dialog_list',title:'t',dialogs:['nothing']}`,
	`{type:'dialog_list',title:'t',dialogs:[{type:'notice'}]}`,
	`{type:'dialog_list',title:'t',dialogs:['server_links'],button_width:0}`,
}

// newDialogs are those that clients read only since a protocol.
var newDialogs = map[string]int32{
	`{type:'notice',title:'t',body:{type:'item',item:'stone'}}`:                         775,
	`{type:'dialog_list',title:'t',dialogs:['server_links',{type:'notice',title:'t'}]}`: 777,
	`{type:'dialog_list',title:'t',dialogs:[{type:'notice',title:'t'},'server_links']}`: 777,
}

func TestDialogsAreChecked(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		check := func(list []string, want bool) {
			for _, text := range list {
				body, err := nbt.Parse(text)
				if err != nil {
					t.Fatal(text, err)
				}
				tree := body.(*nbt.Compound)
				if _, err := c.Append(nil, &out.Dialog{ID: registry.None, Body: tree}); (err == nil) != want {
					t.Errorf("%s: %v", text, err)
				}
				link := nbt.NewCompound().Put("text", "x").Put("click_event", nbt.NewCompound().Put("action", "show_dialog").Put("dialog", tree))
				if _, err := encoded(c, func(e *Encoder) { Text.Write(e, link) }); (err == nil) != want {
					t.Errorf("a link to %s: %v", text, err)
				}
			}
		}
		check(goodDialogs, true)
		check(badDialogs, false)
		for text, since := range newDialogs {
			check([]string{text}, r.protocol >= since)
		}
	})
}
