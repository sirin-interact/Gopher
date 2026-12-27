package layout

// packet is one line of a protocol. Its position is its id.
type packet struct {
	name   string
	fields field
}

func login() []packet {
	return []packet{
		{"login_disconnect", str(1 << 18)},
		{"key", seq(int64s, str(20), bytesUpTo(384), boolean)},
		{"login_finished", seq(uuid, str(16), listUpTo(16, property), uuid, byteBelow(4))},
		{"setup_compression", natural},
		{"custom_query", seq(varint, identifier, rest)},
		{"cookie_request", identifier},
		{"apply_options", byteBelow(4)},
	}
}

var (
	cookie      = seq(identifier, bytesUpTo(5120))
	payload     = seq(identifier, rest)
	packPush    = seq(uuid, text8, str(40), boolean, opt(text))
	transfer    = seq(text8, varint, list(text8, text8))
	reports     = listUpTo(32, str(128), str(4096))
	links       = list(either(below(10), text), text8)
	packs       = list(text8, text8, text8)
	identifiers = list(identifier)
	tags        = list(identifier, list(identifier, list(natural)))
)

func configuration() []packet {
	return []packet{
		{"cookie_request", identifier},
		{"custom_payload", payload},
		{"disconnect", text},
		{"finish_configuration", none},
		{"keep_alive", int64s},
		{"ping", int32s},
		{"reset_chat", none},
		{"registry_data", seq(identifier, list(identifier, opt(anyNBT)))},
		{"resource_pack_pop", opt(uuid)},
		{"resource_pack_push", packPush},
		{"post_effects", identifiers},
		{"store_cookie", cookie},
		{"transfer", transfer},
		{"update_enabled_features", identifiers},
		{"update_tags", tags},
		{"select_known_packs", packs},
		{"custom_report_details", reports},
		{"server_links", links},
		{"clear_dialog", none},
		{"show_dialog", compound},
		{"code_of_conduct", text8},
		{"commands", commands},
	}
}

var (
	angle      = byte8
	angles     = times(2, angle)
	vector     = times(3, double)
	rotation   = times(2, float)
	entityID   = varint
	eventID    = int32s
	container  = natural
	slotIndex  = short
	blockTag   = seq(pos, id("block_entity_type"), compoundOrNone)
	gameMode   = below(4)
	borderSize = double
)

var spawn = seq(id("dimension_type"), identifier, gameMode, below(5), boolean, opt(identifier, pos), varint, varint)

func play() []packet {
	return []packet{
		{"bundle_delimiter", none},
		{"add_entity", seq(entityID, uuid, id("entity_type"), vector, velocity, times(3, angle), varint)},
		{"add_entity_motion", seq(entityID, velocity)},
		{"animate", seq(entityID, byteBelow(3))},
		{"award_stats", list(stat, varint)},
		{"block_changed_ack", natural},
		{"block_destruction", seq(entityID, pos, byte8)},
		{"block_entity_data", blockTag},
		{"block_event", seq(pos, byte8, byte8, id("block"))},
		{"block_update", seq(pos, state)},
		{"boss_event", seq(uuid, bossEvent)},
		{"change_difficulty", seq(below(4), boolean)},
		{"chunk_batch_finished", natural},
		{"chunk_batch_start", none},
		{"chunks_biomes", list(chunkPos, bytesUpTo(maxChunkData))},
		{"clear_titles", boolean},
		{"command_suggestions", seq(varint, natural, natural, list(text8, opt(text)))},
		{"commands", commands},
		{"container_close", container},
		{"container_set_content", seq(container, varint, list(item), item)},
		{"container_set_data", seq(container, short, short)},
		{"container_set_slot", seq(container, varint, slotIndex, item)},
		{"cookie_request", identifier},
		{"cooldown", seq(identifier, varint)},
		{"custom_chat_completions", seq(below(3), list(text8))},
		{"custom_payload", payload},
		{"damage_event", seq(entityID, id("damage_type"), natural, natural, opt(vector))},
		{"debug/block_value", unasked},
		{"debug/chunk_value", unasked},
		{"debug/entity_value", unasked},
		{"debug/event", unasked},
		{"debug_sample", unasked},
		{"delete_chat", packedSignature},
		{"disconnect", text},
		{"disguised_chat", seq(text, chatType)},
		{"entity_event", seq(eventID, entityEvent)},
		{"entity_position_sync", seq(entityID, path, times(3, float), boolean)},
		{"explode", seq(vector, float, int32s, opt(particle), opt(sound), list(particle, float, float, varint))},
		{"add_transient_block", seq(pos, state)},
		{"forget_level_chunk", chunkPos},
		{"game_event", seq(byteBelow(14), float)},
		{"game_rule_values", list(identifier, text8)},
		{"game_test_highlight_pos", seq(pos, pos)},
		{"mount_screen_open", seq(container, varint, eventID)},
		{"hurt_animation", seq(entityID, float)},
		{"initialize_border", seq(double, double, borderSize, borderSize, varlong, varint, varint, varint)},
		{"keep_alive", int64s},
		{"level_chunk_with_light", seq(int32s, int32s, rest)},
		{"level_event", seq(levelEvent, pos, int32s, boolean)},
		{"level_particles", seq(particle, boolean, boolean, vector, times(6, float), varint, below(3))},
		{"light_update", seq(varint, varint, light)},
		{"login", seq(eventID, boolean, identifiers, varint, varint, varint, times(3, boolean), spawn, boolean, boolean)},
		{"low_disk_space_warning", none},
		{"map_item_data", seq(varint, byte8, boolean, opt(list(id("map_decoration_type"), times(3, byte8), opt(text))), mapPatch)},
		{"merchant_offers", seq(container, list(offer), varint, varint, boolean, boolean)},
		{"move_entity_pos", seq(entityID, delta)},
		{"move_entity_pos_rot", seq(entityID, delta, angles)},
		{"move_minecart_along_track", seq(entityID, list(vector, vector, angles, float))},
		{"move_entity_rot", seq(entityID, boolean, angles)},
		{"move_vehicle", seq(vector, rotation)},
		{"open_book", below(2)},
		{"open_screen", seq(container, id("menu"), text)},
		{"open_sign_editor", seq(pos, below(2))},
		{"ping", int32s},
		{"pong_response", int64s},
		{"place_ghost_recipe", seq(container, recipe)},
		{"player_abilities", seq(byteBelow(16), float, float)},
		{"player_chat", playerChat},
		{"player_combat_end", varint},
		{"player_combat_enter", none},
		{"player_combat_kill", seq(entityID, text)},
		{"player_info_remove", list(uuid)},
		{"player_info_update", playerInfo},
		{"player_look_at", seq(below(2), vector, opt(entityID, below(2)))},
		{"player_position", seq(varint, vector, vector, rotation, relatives)},
		{"player_rotation", seq(float, boolean, float, boolean)},
		{"recipe_book_add", seq(list(recipeEntry, byteBelow(4)), boolean)},
		{"recipe_book_remove", list(varint)},
		{"recipe_book_settings", times(8, boolean)},
		{"remove_entities", list(entityID)},
		{"remove_mob_effect", seq(entityID, effect)},
		{"reset_score", seq(text8, opt(text8))},
		{"resource_pack_pop", opt(uuid)},
		{"resource_pack_push", packPush},
		{"post_effects", identifiers},
		{"respawn", seq(spawn, byteBelow(4))},
		{"rotate_head", seq(entityID, angle)},
		{"section_blocks_update", seq(int64s, list(cell))},
		{"select_advancements_tab", opt(identifier)},
		{"server_data", seq(text, opt(bytesUpTo(maxChunkData)))},
		{"set_action_bar_text", text},
		{"set_border_center", seq(double, double)},
		{"set_border_lerp_size", seq(borderSize, borderSize, varlong)},
		{"set_border_size", borderSize},
		{"set_border_warning_delay", varint},
		{"set_border_warning_distance", varint},
		{"set_camera", entityID},
		{"set_chunk_cache_center", seq(varint, varint)},
		{"set_chunk_cache_radius", natural},
		{"set_cursor_item", item},
		{"set_default_spawn_position", seq(identifier, pos, rotation)},
		{"set_display_objective", seq(below(19), text8)},
		{"set_entity_data", seq(entityID, metadata)},
		{"set_entity_link", seq(eventID, eventID)},
		{"set_entity_motion", seq(entityID, velocity)},
		{"set_equipment", seq(entityID, equipment)},
		{"set_experience", seq(float, varint, varint)},
		{"set_health", seq(float, varint, float)},
		{"set_held_slot", below(9)},
		{"set_objective", seq(text8, objective)},
		{"set_passengers", seq(entityID, list(entityID))},
		{"set_player_inventory", seq(varint, item)},
		{"set_player_team", seq(text8, team)},
		{"set_score", seq(text8, text8, varint, opt(text), opt(numberFormat))},
		{"set_simulation_distance", natural},
		{"set_subtitle_text", text},
		{"set_time", seq(int64s, list(id("world_clock"), varlong, float, float))},
		{"set_title_text", text},
		{"set_titles_animation", times(3, int32s)},
		{"sound_entity", seq(sound, soundSource, entityID, float, float, int64s)},
		{"sound", seq(sound, soundSource, times(3, int32s), float, float, int64s)},
		{"start_configuration", none},
		{"stop_sound", stopSound},
		{"store_cookie", cookie},
		{"swing_animation", seq(entityID, below(2), animation)},
		{"system_chat", seq(text, boolean)},
		{"tab_list", seq(text, text)},
		{"tag_query", unasked},
		{"take_item_entity", seq(entityID, entityID, varint)},
		{"teleport_entity", seq(entityID, vector, vector, rotation, relatives, boolean)},
		{"test_instance_block_status", seq(text, opt(times(3, varint)))},
		{"ticking_state", seq(float, boolean)},
		{"ticking_step", varint},
		{"transfer", transfer},
		{"update_advancements", seq(boolean, list(advancement), identifiers, list(identifier, list(text8, opt(int64s))), boolean)},
		{"update_attributes", seq(entityID, listUpTo(128, id("attribute"), double, list(identifier, double, below(3))))},
		{"update_mob_effect", seq(entityID, effect, varint, varint, byteBelow(16))},
		{"update_recipes", seq(list(identifier, list(id("item"))), list(set("item"), slotDisplay))},
		{"update_tags", tags},
		{"projectile_power", seq(entityID, double)},
		{"custom_report_details", reports},
		{"server_links", links},
		{"waypoint", seq(below(3), either(uuid, text8), identifier, opt(raw(3)), choice(none, times(3, varint), times(2, varint), float))},
		{"clear_dialog", none},
		{"show_dialog", holder("dialog", compound)},
	}
}

// serverbound lists the names of the packets that clients send.
var serverbound = [states][]string{
	Login: {"hello", "key", "custom_query_answer", "login_acknowledged", "cookie_response", "options_applied"},
	Configuration: {"client_information", "cookie_response", "custom_payload", "finish_configuration", "keep_alive", "pong", "resource_pack",
		"select_known_packs", "custom_click_action", "accept_code_of_conduct"},
	Play: {"accept_teleportation", "attack", "block_entity_tag_query", "bundle_item_selected", "change_difficulty", "change_game_mode", "chat_ack",
		"chat_command", "chat_command_signed", "chat", "chat_session_update", "chunk_batch_received", "client_command", "client_tick_end",
		"client_information", "command_suggestion", "configuration_acknowledged", "container_button_click", "container_click", "container_close",
		"container_slot_state_changed", "cookie_response", "custom_payload", "debug_subscription_request", "edit_book", "entity_tag_query",
		"interact", "jigsaw_generate", "keep_alive", "lock_difficulty", "move_player_pos", "move_player_pos_rot", "move_player_rot",
		"move_player_status_only", "move_vehicle", "paddle_boat", "pick_item_from_block", "pick_item_from_entity", "ping_request", "place_recipe",
		"player_abilities", "player_action", "player_command", "player_input", "player_loaded", "pong", "punch", "recipe_book_change_settings",
		"recipe_book_seen_recipe", "rename_item", "resource_pack", "seen_advancements", "select_trade", "set_beacon", "set_carried_item",
		"set_command_block", "set_command_minecart", "set_creative_mode_slot", "set_game_rule", "set_jigsaw_block", "set_structure_block",
		"set_test_block", "sign_update", "spectator_action", "teleport_to_entity", "test_instance_block_action", "use_item_on", "use_item",
		"custom_click_action"},
}
