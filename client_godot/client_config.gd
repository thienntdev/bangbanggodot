extends RefCounted

const LIVE_CFG: String = "user://live_server.cfg"
const DEFAULT_ORIGIN: String = "http://127.0.0.1:8080"

var origin: String = DEFAULT_ORIGIN
var transport_kind: String = "websocket"
var websocket_origin: String = ""
var login_host: String = "127.0.0.1"
var login_port: int = 9000
var local_test_only: bool = false
var timeout_seconds: float = 15.0
var ping_seconds: float = 10.0

var custom_asset_root: String = ""
var custom_page_url: String = ""

const DIRECT_WS: String = ""
const DIRECT_PAGES: Array[String] = []
var fallback_ws_origin: String = ""
var direct_seconds: float = 4.0
var direct_off: bool = false

func _init() -> void :
	login_host = str(ProjectSettings.get_setting("bangbang/native_login_host", "127.0.0.1"))
	login_port = int(ProjectSettings.get_setting("bangbang/native_login_port", 9000))
	var app: String = str(ProjectSettings.get_setting("bangbang/android_origin", origin)).trim_suffix("/")
	if not app.is_empty():
		origin = app
	custom_asset_root = str(ProjectSettings.get_setting("bangbang/android_asset_root", ""))
	custom_page_url = str(ProjectSettings.get_setting("bangbang/android_page", ""))

	if FileAccess.file_exists(LIVE_CFG):
		var cfg: ConfigFile = ConfigFile.new()
		if cfg.load(LIVE_CFG) == OK:
			var cfg_origin: String = str(cfg.get_value("server", "origin", "")).strip_edges().trim_suffix("/")
			if not cfg_origin.is_empty():
				origin = cfg_origin
			var cfg_host: String = str(cfg.get_value("server", "login_host", "")).strip_edges()
			if not cfg_host.is_empty():
				login_host = cfg_host
			var cfg_port: int = int(cfg.get_value("server", "login_port", 0))
			if cfg_port > 0 and cfg_port <= 65535:
				login_port = cfg_port
			var cfg_asset: String = str(cfg.get_value("server", "asset_root", "")).strip_edges()
			if not cfg_asset.is_empty():
				custom_asset_root = cfg_asset
			var cfg_page: String = str(cfg.get_value("server", "page", "")).strip_edges()
			if not cfg_page.is_empty():
				custom_page_url = cfg_page

	var env_origin: String = OS.get_environment("BB_ORIGIN").strip_edges().trim_suffix("/")
	if not env_origin.is_empty():
		origin = env_origin
	var env_host: String = OS.get_environment("BB_LOGIN_HOST").strip_edges()
	if not env_host.is_empty():
		login_host = env_host
	var env_port: String = OS.get_environment("BB_LOGIN_PORT").strip_edges()
	if env_port.is_valid_int():
		var p: int = env_port.to_int()
		if p > 0 and p <= 65535:
			login_port = p
	var env_asset: String = OS.get_environment("BB_ASSET_ROOT").strip_edges()
	if not env_asset.is_empty():
		custom_asset_root = env_asset
	var env_page: String = OS.get_environment("BB_PAGE_URL").strip_edges()
	if not env_page.is_empty():
		custom_page_url = env_page

	if login_host == "127.0.0.1" and not origin.begins_with(DEFAULT_ORIGIN):
		var parsed: String = _host_of(origin)
		if not parsed.is_empty():
			login_host = parsed

	pick_websocket_route()

static func _host_of(url: String) -> String:
	var s: String = url
	var scheme_end: int = s.find("://")
	if scheme_end >= 0:
		s = s.substr(scheme_end + 3)
	var slash: int = s.find("/")
	if slash >= 0:
		s = s.substr(0, slash)
	var colon: int = s.find(":")
	if colon >= 0:
		s = s.substr(0, colon)
	return s.strip_edges()

func asset_root() -> String:
	var raw: String = custom_asset_root.strip_edges()
	if raw.is_empty() or (raw.begins_with(DEFAULT_ORIGIN + "/") and origin != DEFAULT_ORIGIN):
		return origin + "/godot/a/"
	return raw if raw.ends_with("/") else raw + "/"

func update_page() -> String:
	var raw: String = custom_page_url.strip_edges()
	if raw.is_empty() or (raw.begins_with(DEFAULT_ORIGIN + "/") and origin != DEFAULT_ORIGIN):
		return origin + "/godot/app/lc/"
	return raw if raw.ends_with("/") else raw + "/"

func pick_websocket_route() -> void :
	websocket_origin = origin.replace("https://", "wss://").replace("http://", "ws://")
	fallback_ws_origin = ""
	if origin in DIRECT_PAGES:
		fallback_ws_origin = websocket_origin
		websocket_origin = DIRECT_WS


func direct_ready() -> bool:
	return not fallback_ws_origin.is_empty() and not direct_off

func endpoint(role: String, region: Dictionary = {}) -> Dictionary:
	if role not in ["login", "gate", "comm"]:
		return {}
	if transport_kind == "websocket":
		if not websocket_origin.begins_with("ws://") and not websocket_origin.begins_with("wss://"):
			return {}
		var base: String = fallback_ws_origin if direct_off and not fallback_ws_origin.is_empty() else websocket_origin
		return {"url": base + "/ws/" + role, "origin": origin}
	var host: String = login_host if role == "login" else str(region.get(role + "_realm", "127.0.0.1"))
	var port: int = login_port if role == "login" else int(region.get(role + "_port", 9001))
	if host.is_empty() or port < 1 or port > 65535:
		return {}
	if local_test_only and (host != "127.0.0.1" or port in [9000, 9001, 41843]):
		return {}
	return {"host": host, "port": port}

func server_entry() -> Dictionary:

	return {"sid": 299001, "name": "BangBang", "ip": login_host, "port": login_port, 
		"isDefault": 1, "isMaintaining": 0, "cantCreate": 0, "openDesc": ""}
