-- Trans-lator: hands chat messages to the Trans-lator desktop app for translation.
--
-- WoW addons cannot reach the internet, so this addon paints each chat
-- message as a tiny strip of coloured squares in the top-left corner of the
-- game window. The Trans-lator app reads those pixels back into exact text,
-- translates it and shows it in its overlay. Nothing is sent to or read from
-- the game client other than through Blizzard's normal addon API.
--
-- Strip protocol (must match decode.go in the app):
--   Grid of COLS x ROWS cells, each cell CELL x CELL physical pixels.
--   Every cell carries three 4-bit "nibbles", one per colour channel, drawn
--   as level * 17 (0, 17, 34 ... 255).
--   cells 0-3    marker   (15,0,15) (0,15,0) (15,15,0) (0,0,15)
--   cells 4-19   calibration, cell 4+i = (i,i,i)
--   cell  20     sequence number (12 bits)
--   cell  21     payload length in bytes (12 bits)
--   cells 22-23  Fletcher checksum over the payload (mod 4095), low then high
--   cells 24+    payload bytes, two nibbles per byte (high nibble first),
--                packed three nibbles per cell (R, G, B)
--   Payload: type \031 channelNumber \031 channelName \031 sender \031 text
--   HDR mode draws those same nibbles in four stacked grids, one bit per
--   colour channel, most significant bit first. Only 0 and 255 are used.

local ADDON, ns = ...
local COLS, ROWS = 64, 6
local NCELLS = COLS * ROWS
local HEADER = 24
local MAXBYTES = math.floor((NCELLS - HEADER) * 3 / 2)
local SEP = "\031"

local defaults = {
  enabled = true,
  hdr = false,
  cell = 2,          -- physical pixels per cell
  hold = 0.15,       -- seconds each message stays on screen (0.15 so a stutter in combat doesn't lose lines)
  autohide = true,   -- hide the strip when there is nothing to send
  friendsOnly = false, -- only translate whispers from people on your friends list
  customPresets = {},  -- name -> { groups = {...}, friendsOnly = bool }
  channelIgnore = {},  -- channel key ("general") -> true = never send
  channelOnly = {},    -- if not empty, send only these channels
  minimap = { hide = false, angle = 215 },
  groups = { whisper = true, say = true, party = true, raid = true,
             guild = true, channel = true, instance = true },
}

-- chat event -> { type code, settings group }
local EVENTS = {
  CHAT_MSG_WHISPER             = { "W", "whisper" },
  CHAT_MSG_BN_WHISPER          = { "B", "whisper" },
  -- your own whispers ("w"/"b" = sent by you; sender is the recipient)
  CHAT_MSG_WHISPER_INFORM      = { "w", "whisper" },
  CHAT_MSG_BN_WHISPER_INFORM   = { "b", "whisper" },
  CHAT_MSG_SAY                 = { "S", "say" },
  CHAT_MSG_YELL                = { "Y", "say" },
  CHAT_MSG_EMOTE               = { "E", "say" },
  CHAT_MSG_PARTY               = { "P", "party" },
  CHAT_MSG_PARTY_LEADER        = { "P", "party" },
  CHAT_MSG_RAID                = { "R", "raid" },
  CHAT_MSG_RAID_LEADER         = { "R", "raid" },
  CHAT_MSG_RAID_WARNING        = { "R", "raid" },
  CHAT_MSG_GUILD               = { "G", "guild" },
  CHAT_MSG_OFFICER             = { "O", "guild" },
  CHAT_MSG_CHANNEL             = { "C", "channel" },
  CHAT_MSG_BATTLEGROUND        = { "I", "instance" },
  CHAT_MSG_BATTLEGROUND_LEADER = { "I", "instance" },
  CHAT_MSG_INSTANCE_CHAT       = { "I", "instance" },
  CHAT_MSG_INSTANCE_CHAT_LEADER= { "I", "instance" },
}

local db
local strip, driver
local textures = {}
local levels = {}      -- flat: levels[cell*3 + ch], ch 0..2
local queue, qhead, qtail = {}, 1, 0
local seq = 0
local since = 0
local pinned = false   -- /tl show keeps the strip visible
local me

local T = ns.T or function(s) return s end

local function say(msg)
  DEFAULT_CHAT_FRAME:AddMessage("|cff5bcefaT|r|cfff5a9b8r|r|cffffffffa|r|cfff5a9b8n|r|cff5bcefas|r|cffb4b4b4-lator|r: " .. msg)
end

local function copyDefaults(src, dst)
  for k, v in pairs(src) do
    if type(v) == "table" then
      if type(dst[k]) ~= "table" then dst[k] = {} end
      copyDefaults(v, dst[k])
    elseif dst[k] == nil then
      dst[k] = v
    end
  end
  return dst
end

---------------------------------------------------------------------------
-- Strip layout: size the frame so one of its units is one physical pixel.
---------------------------------------------------------------------------
local function layout()
  if not strip then return end
  local _, physH = GetPhysicalScreenSize()
  if physH and physH > 0 then
    -- UIParent height in its own units times its effective scale is the
    -- screen height in base units (768); divide by the real pixel height.
    local base = GetScreenHeight() * UIParent:GetEffectiveScale()
    strip:SetScale(base / physH)
  end

  local c = db.cell
  local planes = db.hdr and 4 or 1
  strip:SetSize(COLS * c, ROWS * c * planes)
  strip:ClearAllPoints()
  strip:SetPoint("TOPLEFT", UIParent, "TOPLEFT", 0, 0)
  for i = 0, NCELLS * planes - 1 do
    local t = textures[i]
    if not t then
      t = strip:CreateTexture(nil, "OVERLAY")
      if t.SetSnapToPixelGrid then t:SetSnapToPixelGrid(false) end
      if t.SetTexelSnappingBias then t:SetTexelSnappingBias(0) end
      t:SetColorTexture(0, 0, 0, 1)
      textures[i] = t
    end
    t:Show()
    t:SetSize(c, c)
    t:ClearAllPoints()
    t:SetPoint("TOPLEFT", strip, "TOPLEFT", (i % COLS) * c, -math.floor(i / COLS) * c)
  end
  for i = NCELLS * planes, NCELLS * 4 - 1 do
    if textures[i] then textures[i]:Hide() end
  end
end

local function buildStrip()
  strip = CreateFrame("Frame", "TranslatorStrip", nil)
  strip:SetFrameStrata("TOOLTIP")
  strip:SetFrameLevel(9000)
  strip:SetClampedToScreen(false)
  strip:EnableMouse(false)
  strip:Hide()
  layout()
end

---------------------------------------------------------------------------
-- Encoding
---------------------------------------------------------------------------
local function setCell(i, r, g, b)
  levels[i * 3], levels[i * 3 + 1], levels[i * 3 + 2] = r, g, b
end

local function set12(i, v)
  setCell(i, math.floor(v / 256) % 16, math.floor(v / 16) % 16, v % 16)
end

local function fletcher(s)
  local a, b = 0, 0
  for i = 1, #s do
    a = (a + s:byte(i)) % 4095
    b = (b + a) % 4095
  end
  return a, b
end

-- Fill `levels` with a full frame for payload `s`. Exposed for tests.
local function encode(s, sequence)
  for i = 0, NCELLS * 3 - 1 do levels[i] = 0 end
  setCell(0, 15, 0, 15); setCell(1, 0, 15, 0)
  setCell(2, 15, 15, 0); setCell(3, 0, 0, 15)
  for i = 0, 15 do setCell(4 + i, i, i, i) end
  local a, b = fletcher(s)
  set12(20, sequence); set12(21, #s); set12(22, a); set12(23, b)
  local n = HEADER * 3
  for i = 1, #s do
    local byte = s:byte(i)
    levels[n] = math.floor(byte / 16); levels[n + 1] = byte % 16
    n = n + 2
  end
  return levels
end

local function paint(hdr, target)
  for plane = 0, hdr and 3 or 0 do
    local divisor = 2 ^ (3 - plane)
    for i = 0, NCELLS - 1 do
      local r, g, b = levels[i * 3], levels[i * 3 + 1], levels[i * 3 + 2]
      if hdr then
        r, g, b = math.floor(r / divisor) % 2, math.floor(g / divisor) % 2, math.floor(b / divisor) % 2
      else
        r, g, b = r / 15, g / 15, b / 15
      end
      target[plane * NCELLS + i]:SetColorTexture(r, g, b, 1)
    end
  end
end

---------------------------------------------------------------------------
-- Text cleanup
---------------------------------------------------------------------------
-- Links become "|cn<kind>:[Name]" so the app can colour them:
-- IQ0..IQ8 = item of that quality, Q = quest, S = spell, A = achievement.
local QUALITY_HEX = { ["9d9d9d"] = 0, ["ffffff"] = 1, ["1eff00"] = 2, ["0070dd"] = 3, ["0070ff"] = 3,
  ["a335ee"] = 4, ["ff8000"] = 5, ["e6cc80"] = 6, ["00ccff"] = 7 }
local SPELLISH = { spell = true, enchant = true, talent = true, trade = true, mount = true, battlepet = true }

local function linkMark(color, kind, data, name)
  local known = kind == "item" or kind == "quest" or kind == "achievement" or SPELLISH[kind]
  if not known then return name end -- player, channel, url…: just the text
  if name:sub(1, 1) ~= "[" then name = "[" .. name .. "]" end
  if kind == "item" then
    local q = color and tonumber(color:match("^|cnIQ(%d)"))
    if not q and color then
      local hex = color:match("^|c%x%x(%x%x%x%x%x%x)$")
      q = hex and QUALITY_HEX[hex:lower()]
    end
    if not q then
      local id = tonumber((data or ""):match("^(%d+)"))
      if id and C_Item and C_Item.GetItemQualityByID then
        q = C_Item.GetItemQualityByID(id)
      elseif id and GetItemInfo then
        q = select(3, GetItemInfo(id))
      end
    end
    return "|cnIQ" .. tostring(tonumber(q) or 1) .. ":" .. name
  elseif kind == "quest" then
    return "|cnQ:" .. name
  elseif SPELLISH[kind] then
    return "|cnS:" .. name
  elseif kind == "achievement" then
    return "|cnA:" .. name
  end
  return name
end

local function markLinks(s)
  s = s:gsub("(|c[^|]+)|H(%a+):([^|]*)|h(.-)|h|r", linkMark)
  s = s:gsub("|H(%a+):([^|]*)|h(.-)|h", function(k, d, n) return linkMark(nil, k, d, n) end)
  -- other "|cnNAME:" colour codes (not one of our marks) go away
  s = s:gsub("(|cn[%w_]*:)(.?)", function(code, c)
    if c == "[" and (code:match("^|cnIQ%d:$") or code == "|cnQ:" or code == "|cnS:" or code == "|cnA:") then
      return nil
    end
    return c
  end)
  return s
end

local function clean(s)
  if type(s) ~= "string" then return "" end
  s = s:gsub("||", "\001")
  s = markLinks(s)
  s = s:gsub("|c%x%x%x%x%x%x%x%x", ""):gsub("|r", "")
  s = s:gsub("|T.-|t", ""):gsub("|A.-|a", "")
  s = s:gsub("|K.-|k", "?")
  s = s:gsub("|n", " ")
  s = s:gsub("\001", "|")
  s = s:gsub(SEP, " ")
  return s
end

-- Cut a string to at most n bytes without splitting a UTF-8 character.
local function cutUtf8(s, n)
  if #s <= n then return s end
  s = s:sub(1, n)
  while #s > 0 do
    local last = s:byte(#s)
    if last < 128 then break end
    -- walk back to the lead byte of the final character
    local i = #s
    while i > 1 and s:byte(i) >= 128 and s:byte(i) < 192 do i = i - 1 end
    local lead = s:byte(i)
    local need = (lead >= 240 and 4) or (lead >= 224 and 3) or (lead >= 192 and 2) or 1
    if #s - i + 1 >= need then break end
    s = s:sub(1, i - 1)
  end
  return s
end

---------------------------------------------------------------------------
-- Queue + driver (OnUpdate only runs while there is work)
---------------------------------------------------------------------------
local function enqueue(payload)
  qtail = qtail + 1
  queue[qtail] = payload
  if qtail - qhead + 1 > 60 then           -- drop oldest if flooded
    queue[qhead] = nil
    qhead = qhead + 1
  end
  driver:Show()
end

local function onUpdate(_, elapsed)
  since = since + elapsed
  if qhead <= qtail then
    if since >= db.hold then
      local payload = queue[qhead]
      queue[qhead] = nil
      qhead = qhead + 1
      seq = (seq + 1) % 4096
      encode(payload, seq)
      paint(db.hdr, textures)
      strip:Show()
      since = 0
    end
  elseif since >= db.hold + 0.4 then
    if db.autohide and not pinned then strip:Hide() end
    driver:Hide()
    qhead, qtail = 1, 0
  end
end

local rememberSent -- set by the combat resync below
local function send(code, chanNum, chanName, sender, text, class)
  local who = clean(sender or "")
  if type(class) == "string" and class ~= "" then who = who .. "\030" .. class end -- class colours
  local head = table.concat({ code, tostring(chanNum or ""), clean(chanName or ""),
                              who, "" }, SEP)
  local payload = cutUtf8(head .. clean(text), MAXBYTES)
  if rememberSent then rememberSent(text) end
  enqueue(payload)
end

---------------------------------------------------------------------------
-- Events
---------------------------------------------------------------------------
-- Is the sender on your friends list (character or Battle.net friend)?
local function isFriend(sender, guid)
  if guid and C_FriendList and C_FriendList.IsFriend then
    local ok, r = pcall(C_FriendList.IsFriend, guid)
    if ok and r then return true end
  end
  if type(sender) == "string" and C_FriendList and C_FriendList.GetFriendInfo then
    local ok, info = pcall(C_FriendList.GetFriendInfo, (sender:match("^[^-]+")))
    if ok and info then return true end
  end
  if guid and C_BattleNet and C_BattleNet.GetGameAccountInfoByGUID then
    local ok, info = pcall(C_BattleNet.GetGameAccountInfoByGUID, guid)
    if ok and info then return true end
  end
  return false
end

-- Retail (Midnight and later) hands chat to addons as "secret values" during
-- Mythic+ keys, PvP matches and boss fights: they can be shown but not read.
-- Tell the app once in a while instead of erroring on them.
local issecret = issecretvalue or function() return false end
local lastHiddenNote = -100

local function isHidden(...)
  for i = 1, select("#", ...) do
    if issecret((select(i, ...))) then return true end
  end
  return false
end

-- Per-channel filter. A channel's key is its name without the
-- zone or number: "General - Riverglades" -> "general", "LookingForGroup 54" -> "lookingforgroup".
local function chanKey(name)
  if type(name) ~= "string" then return "" end
  name = name:lower():gsub("%s+%-%s+.*$", ""):gsub("%s*%d+$", "")
  return name
end

local function channelAllowed(chanBase)
  local k = chanKey(chanBase)
  if k == "" then return true end
  if next(db.channelOnly) then return db.channelOnly[k] == true end
  return not db.channelIgnore[k]
end

-- Channels you're in now: { num, name, key }.
local function joinedChannels()
  local out, t = {}, { GetChannelList() }
  for i = 1, #t, 3 do
    if type(t[i + 1]) == "string" then
      out[#out + 1] = { num = t[i], name = t[i + 1], key = chanKey(t[i + 1]) }
    end
  end
  return out
end

-- Click on a channel's checkbox: with a whitelist, add/remove it there;
-- otherwise add/remove it from the ignore list.
local function toggleChannel(key)
  if next(db.channelOnly) then
    db.channelOnly[key] = (not db.channelOnly[key]) or nil
  else
    db.channelIgnore[key] = (not db.channelIgnore[key]) or nil
  end
end

-- The sender's class ("MAGE"), for coloured names in the app.
local function classOf(guid)
  if type(guid) ~= "string" or guid == "" or not GetPlayerInfoByGUID then return nil end
  local ok, _, class = pcall(GetPlayerInfoByGUID, guid)
  if ok and type(class) == "string" then return class end
  return nil
end

-- Battle.net names reach addons as protected |K strings (they
-- came out as "?"). Use the friend's character name if they're in WoW,
-- otherwise their BattleTag without the number.
local function bnFriend(bnID)
  if type(bnID) ~= "number" or issecret(bnID) then return nil end
  if C_BattleNet and C_BattleNet.GetAccountInfoByID then
    local ok, acc = pcall(C_BattleNet.GetAccountInfoByID, bnID)
    if ok and type(acc) == "table" then
      local game = acc.gameAccountInfo
      local name = game and game.characterName
      if type(name) ~= "string" or name == "" or issecret(name) then
        name = type(acc.battleTag) == "string" and not issecret(acc.battleTag) and acc.battleTag:match("^[^#]+") or nil
      end
      if name then return name, game and game.playerGuid end
    end
  end
  if BNGetFriendInfoByID then
    local ok, _, _, tag, _, char = pcall(BNGetFriendInfoByID, bnID)
    if ok then
      if type(char) == "string" and char ~= "" and not issecret(char) then return char end
      if type(tag) == "string" and not issecret(tag) then return tag:match("^[^#]+") end
    end
  end
  return nil
end

-- Combat resync. During boss fights and other restricted
-- combat Blizzard hands chat events to addons as unreadable "secret" values,
-- but WoW's own chat window still shows them. When the fight ends, read the
-- lines the chat windows got meanwhile and send the ones the app missed.
local recentSent, recentCount = {}, 0
local plainLine -- defined below, with the chat formats
rememberSent = function(text)
  if type(text) ~= "string" or issecret(text) then return end
  recentSent[plainLine(text)] = GetTime() -- same form the resync reads back
  recentCount = recentCount + 1
  if recentCount > 300 then
    local now = GetTime()
    recentCount = 0
    for k, t in pairs(recentSent) do
      if now - t > 900 then recentSent[k] = nil else recentCount = recentCount + 1 end
    end
  end
end

-- chat line formats -> { type code, settings group }; most specific first
local CHAT_FORMATS = {
  { "CHAT_PARTY_LEADER_GET", "P", "party" }, { "CHAT_PARTY_GUIDE_GET", "P", "party" }, { "CHAT_PARTY_GET", "P", "party" },
  { "CHAT_RAID_WARNING_GET", "R", "raid" }, { "CHAT_RAID_LEADER_GET", "R", "raid" }, { "CHAT_RAID_GET", "R", "raid" },
  { "CHAT_OFFICER_GET", "O", "guild" }, { "CHAT_GUILD_GET", "G", "guild" },
  { "CHAT_INSTANCE_CHAT_LEADER_GET", "I", "instance" }, { "CHAT_INSTANCE_CHAT_GET", "I", "instance" },
  { "CHAT_BATTLEGROUND_LEADER_GET", "I", "instance" }, { "CHAT_BATTLEGROUND_GET", "I", "instance" },
  { "CHAT_WHISPER_INFORM_GET", "w", "whisper" }, { "CHAT_BN_WHISPER_INFORM_GET", "b", "whisper" },
  { "CHAT_WHISPER_GET", "W", "whisper" }, { "CHAT_BN_WHISPER_GET", "B", "whisper" },
  { "CHAT_YELL_GET", "Y", "say" }, { "CHAT_SAY_GET", "S", "say" },
}

plainLine = function(s)
  s = markLinks(s)
  s = s:gsub("|c%x%x%x%x%x%x%x%x", ""):gsub("|r", "")
  s = s:gsub("|T.-|t", ""):gsub("|A.-|a", "")
  return s
end

local function patEscape(s) return (s:gsub("([%%%^%$%(%)%.%[%]%*%+%-%?])", "%%%1")) end

local linePatterns
local function buildPatterns()
  linePatterns = {}
  for _, f in ipairs(CHAT_FORMATS) do
    local g = _G[f[1]]
    if type(g) == "string" then
      local a, b = plainLine(g):match("^%s*(.-)%%s(.*)$")
      if a then
        linePatterns[#linePatterns + 1] = { "^" .. patEscape(a) .. "(.-)" .. patEscape(b) .. "(.*)$", f[2], f[3] }
      end
    end
  end
end

-- parseLine turns a chat window line back into code, group, channel, sender, text.
local function parseLine(line)
  local s = plainLine(line)
  s = s:gsub("^%[?%d%d?:%d%d[:%d]*%s*[AaPp]?[Mm]?%]?%s+", "") -- timestamp
  local function who(n) return (n:gsub("^<.->%s*", ""):gsub("^%[(.-)%]$", "%1")) end
  local num, chan, sender, text = s:match("^%[(%d+)%. ([^%]]+)%] (.-): (.*)$")
  if num then return "C", "channel", num, chan, who(sender), text end
  if not linePatterns then buildPatterns() end
  for _, p in ipairs(linePatterns) do
    local sender2, text2 = s:match(p[1])
    if sender2 and sender2 ~= "" then return p[2], p[3], "", "", who(sender2), text2 end
  end
end

local combat -- set while chat is hidden: { marks = { [frame] = lines }, missed, tries, scheduled }

local function chatFrames()
  local out = {}
  for i = 1, (NUM_CHAT_WINDOWS or 10) do
    local f = _G["ChatFrame" .. i]
    if f and f.GetNumMessages and f.GetMessageInfo then out[#out + 1] = f end
  end
  return out
end

local function noteHidden()
  if not combat then
    combat = { marks = {}, missed = 0, tries = 0 }
    for _, f in ipairs(chatFrames()) do combat.marks[f] = f:GetNumMessages() or 0 end
  end
  combat.missed = combat.missed + 1
end

local resync
local function scheduleResync(delay)
  if not combat or combat.scheduled then return end
  combat.scheduled = true
  if C_Timer and C_Timer.After then C_Timer.After(delay, resync) else resync() end
end

resync = function()
  local c = combat
  if not c then return end
  c.scheduled = false
  local recovered, secret, done = 0, 0, {}
  for _, f in ipairs(chatFrames()) do
    local n = f:GetNumMessages() or 0
    local mark = c.marks[f] or n
    local from = n > mark and mark + 1 or math.max(1, n - c.missed - 40)
    for i = math.max(from, n - 200), n do
      local ok, msg = pcall(f.GetMessageInfo, f, i)
      if ok and msg ~= nil then
        if issecret(msg) then
          secret = secret + 1
        elseif type(msg) == "string" then
          local code, group, chanNum, chanName, sender, text = parseLine(msg)
          local k = code and (sender .. "\0" .. text)
          if code and text ~= "" and not recentSent[text] and not done[k] and db.groups[group]
             and (code ~= "C" or channelAllowed(chanName)) then
            done[k] = true
            recovered = recovered + 1
            send(code, chanNum, chanName, sender, text)
          end
        end
      end
    end
  end
  -- tell the app what happened, for its debug log
  enqueue(table.concat({ "Z", "", "", "", ("recovered=%d secret=%d tries=%d missed=%d"):format(recovered, secret, c.tries, c.missed) }, SEP))
  if secret > 0 and c.tries < 5 then -- still restricted: try again shortly
    c.tries = c.tries + 1
    scheduleResync(3)
    return
  end
  combat = nil
  if recovered > 0 then
    say(T("recovered %d messages from the fight."):format(recovered))
  elseif secret > 0 then
    say(T("Blizzard kept %d messages from the fight hidden; read them in WoW's chat."):format(secret))
  end
end

local function onChat(event, ...)
  if not db.enabled then return end
  local text, sender, _, _, _, _, _, chanNum, chanBase, _, _, guid, bnID = ...
  local info = EVENTS[event]
  if not info or not db.groups[info[2]] then return end
  if isHidden(text, sender, chanNum, chanBase, guid) then
    noteHidden()
    local now = GetTime()
    if now - lastHiddenNote > 30 then
      lastHiddenNote = now
      enqueue(table.concat({ "X", "", "", "", "" }, SEP))
    end
    return
  end
  if combat then scheduleResync(1) end -- chat is readable again
  if type(text) ~= "string" or text == "" then return end
  if info[1] == "B" or info[1] == "b" then
    local name, pguid = bnFriend(bnID)
    if name then sender = name end
    if pguid and not guid then guid = pguid end
  end
  if info[1] == "W" and db.friendsOnly and not isFriend(sender, guid) then return end
  if info[1] == "C" and not channelAllowed(chanBase) then return end
  if info[1] == "C" then
    send("C", chanNum, chanBase, sender, text, classOf(guid))
  else
    send(info[1], "", "", sender, text, classOf(guid))
  end
end

-- Tell the app which character you're playing, so it can alert you when
-- someone mentions you. Sent at login and every few minutes (the app may
-- start after you log in).
local function sendName()
  if db and db.enabled and me then
    enqueue(table.concat({ "N", "", "", clean(me), "" }, SEP))
  end
end

local events = CreateFrame("Frame")
events:RegisterEvent("ADDON_LOADED")
events:RegisterEvent("PLAYER_LOGIN")
events:RegisterEvent("DISPLAY_SIZE_CHANGED")
events:RegisterEvent("UI_SCALE_CHANGED")
for ev in pairs(EVENTS) do
  pcall(events.RegisterEvent, events, ev)  -- some events don't exist on every client
end
for _, ev in ipairs({ "PLAYER_REGEN_ENABLED", "ENCOUNTER_END", "CHALLENGE_MODE_COMPLETED", "PVP_MATCH_COMPLETE" }) do
  pcall(events.RegisterEvent, events, ev) -- fight over: recover hidden chat
end

events:SetScript("OnEvent", function(_, event, ...)
  if event == "ADDON_LOADED" then
    if ... ~= ADDON then return end
    TranslatorDB = copyDefaults(defaults, TranslatorDB or {})
    db = TranslatorDB
    if db.hold == 0.1 then db.hold = 0.15 end -- steadier in combat
    buildStrip()
    driver = CreateFrame("Frame")
    driver:Hide()
    driver:SetScript("OnUpdate", onUpdate)
    if ns.OnLoaded then ns.OnLoaded() end
  elseif event == "PLAYER_LOGIN" then
    me = UnitName("player")
    layout()
    sendName()
    if C_Timer and C_Timer.NewTicker then C_Timer.NewTicker(300, sendName) end
    say(T("loaded. Type /tl for settings."))
  elseif event == "DISPLAY_SIZE_CHANGED" or event == "UI_SCALE_CHANGED" then
    layout()
  elseif event == "PLAYER_REGEN_ENABLED" or event == "ENCOUNTER_END"
      or event == "CHALLENGE_MODE_COMPLETED" or event == "PVP_MATCH_COMPLETE" then
    scheduleResync(2)
  elseif db then
    onChat(event, ...)
  end
end)

---------------------------------------------------------------------------
-- Presets
---------------------------------------------------------------------------
local GROUPS = { "whisper", "say", "party", "raid", "guild", "channel", "instance" }

local function preset(friendsOnly, ...)
  local g = {}
  for _, k in ipairs(GROUPS) do g[k] = false end
  for _, k in ipairs({ ... }) do g[k] = true end
  return { groups = g, friendsOnly = friendsOnly }
end

-- Built-in presets, in display order.
local PRESETS = {
  { key = "everything", name = "Everything", desc = "All chat types, including public channels",
    p = preset(false, "whisper", "say", "party", "raid", "guild", "channel", "instance") },
  { key = "friendsgroup", name = "Friends & group", desc = "Whispers from friends, party, raid and battlegrounds",
    p = preset(true, "whisper", "party", "raid", "instance") },
  { key = "group", name = "Group only", desc = "Party, raid and battleground chat",
    p = preset(false, "party", "raid", "instance") },
  { key = "social", name = "Social", desc = "Whispers, say/yell and guild, no public channels",
    p = preset(false, "whisper", "say", "guild") },
  { key = "nearby", name = "Nearby & whispers", desc = "Whispers plus people talking near you",
    p = preset(false, "whisper", "say") },
  { key = "quiet", name = "Friends only", desc = "Only whispers from your friends list",
    p = preset(true, "whisper") },
}

local function applyPreset(p)
  for _, k in ipairs(GROUPS) do db.groups[k] = p.groups[k] and true or false end
  db.friendsOnly = p.friendsOnly and true or false
end

local function matches(p)
  for _, k in ipairs(GROUPS) do
    if (db.groups[k] and true or false) ~= (p.groups[k] and true or false) then return false end
  end
  return (db.friendsOnly and true or false) == (p.friendsOnly and true or false)
end

-- Name of the preset the current settings match, or nil for "custom".
local function activePresetName()
  for _, e in ipairs(PRESETS) do if matches(e.p) then return e.name, false end end
  for name, p in pairs(db.customPresets) do if matches(p) then return name, true end end
  return nil
end

local function saveCustomPreset(name)
  name = (name or ""):gsub("^%s+", ""):gsub("%s+$", "")
  if name == "" then return false, T("type a name first") end
  local count = 0
  for _ in pairs(db.customPresets) do count = count + 1 end
  if not db.customPresets[name] and count >= 8 then return false, T("you can save up to 8 presets") end
  local g = {}
  for _, k in ipairs(GROUPS) do g[k] = db.groups[k] and true or false end
  db.customPresets[name] = { groups = g, friendsOnly = db.friendsOnly and true or false }
  return true
end

---------------------------------------------------------------------------
-- Slash commands
---------------------------------------------------------------------------
local function onOff(v) return v and ("|cff40ff40" .. T("on") .. "|r") or ("|cffff4040" .. T("off") .. "|r") end

local function presetLabel(name, isCustom)
  if not name then return T("custom") end
  return isCustom and name or T(name)
end

local function status()
  say(T("translation feed %s, preset: %s"):format(onOff(db.enabled), presetLabel(activePresetName())))
  local g = {}
  for _, k in ipairs(GROUPS) do g[#g + 1] = k .. " " .. onOff(db.groups[k]) end
  say(table.concat(g, ", ") .. ", " .. T("whispers from friends only %s"):format(onOff(db.friendsOnly)))
  say(T("/tl opens the settings window. Also:") .. " status | on | off | test | show | preset <name> | all")
end

local function findPreset(arg)
  arg = (arg or ""):lower():gsub("%s+", "")
  if arg == "" then return PRESETS[2] end -- plain "/tl preset" = Friends & group
  for _, e in ipairs(PRESETS) do
    if e.key == arg or e.name:lower():gsub("%s+", "") == arg or T(e.name):lower():gsub("%s+", "") == arg then return e end
  end
  for name, p in pairs(db.customPresets) do
    if name:lower():gsub("%s+", "") == arg then return { name = name, p = p, custom = true } end
  end
end

local function togglePin()
  pinned = not pinned
  if pinned then strip:Show() elseif db.autohide then strip:Hide() end
  return pinned
end

local SAMPLES = {
  es = { "W", "", "", "¡Hola! ¿Quieres hacer Deadmines conmigo? Necesitamos un tanque." },
  ru = { "C", "4", "LookingForGroup", "Ищу группу в Мертвые копи, нужен танк и хил" },
  pt = { "G", "", "", "Alguém pode me ajudar com a missão em Westfall?" },
  de = { "P", "", "", "Hat jemand Lust, später Scholomance zu machen? Wir brauchen noch einen Heiler." },
  fr = { "W", "", "", "Salut ! Tu veux venir avec nous au Monastère Écarlate ?" },
  ja = { "W", "", "", "こんにちは！一緒にダンジョンに行きませんか？タンクを探しています。" },
  zh = { "C", "4", "LookingForGroup", "有人去死亡矿井吗？需要一个坦克和一个治疗。" },
  ko = { "P", "", "", "안녕하세요! 같이 던전 가실래요? 힐러가 필요해요." },
}
local SAMPLE_ORDER = { "es", "ru", "pt", "de", "fr", "ja", "zh", "ko" }

-- /tl test [language|all|asia]: sample messages for checking the app.
local function sendTest(which)
  which = (which or ""):lower()
  local list
  if which == "" then list = { "es", "ru", "pt" }
  elseif which == "all" then list = SAMPLE_ORDER
  elseif which == "asia" or which == "cjk" then list = { "ja", "zh", "ko" }
  elseif SAMPLES[which] then list = { which }
  else return 0 end
  for _, code in ipairs(list) do
    local m = SAMPLES[code]
    send(m[1], m[2], m[3], "Trans-lator", m[4])
  end
  return #list
end

SLASH_TRANSLATOR1 = "/tl"
SLASH_TRANSLATOR2 = "/translator"
SlashCmdList.TRANSLATOR = function(msg)
  local cmd, arg = (msg or ""):match("^%s*(%S*)%s*(.-)%s*$")
  cmd = cmd:lower()
  if cmd == "" or cmd == "config" or cmd == "options" then
    if ns.ToggleConfig then ns.ToggleConfig() else status() end
  elseif cmd == "status" or cmd == "help" then
    status()
  elseif cmd == "on" or cmd == "off" then
    db.enabled = (cmd == "on"); say(T("translation feed %s"):format(onOff(db.enabled)))
  elseif cmd == "test" then
    local n = sendTest(arg)
    if n == 1 then say(T("sent 1 test message."))
    elseif n > 1 then say(T("sent %d test messages."):format(n))
    else say(T("usage: /tl test [language], where language is es, ru, pt, de, fr, ja, zh, ko, asia or all")) end
  elseif cmd == "show" then
    say(T("strip pinned %s"):format(onOff(togglePin())))
  elseif cmd == "hdr" then
    db.hdr = not db.hdr
    layout()
    if levels[0] then paint(db.hdr, textures) end
    say("HDR: " .. onOff(db.hdr))
  elseif cmd == "autohide" then
    db.autohide = not db.autohide
    if db.autohide and not pinned and not driver:IsShown() then strip:Hide() else strip:Show() end
    say(T("autohide %s"):format(onOff(db.autohide)))
  elseif cmd == "cell" then
    local n = tonumber(arg)
    if n and n >= 1 and n <= 4 then db.cell = math.floor(n); layout(); say(T("cell size %dpx"):format(db.cell))
    else say(T("cell size must be 1-4")) end
  elseif cmd == "channels" or cmd == "canales" then
    if arg == "all" or arg == "todos" then
      wipe(db.channelIgnore); wipe(db.channelOnly)
      say(T("translating every channel again."))
    else
      local only = next(db.channelOnly) ~= nil
      say(only and T("translating only the checked channels:") or T("channels:"))
      for _, c in ipairs(joinedChannels()) do
        local on = channelAllowed(c.name)
        say(("  %d. %s  %s"):format(c.num, c.name, on and ("|cff40ff40" .. T("translated") .. "|r") or ("|cffff4040" .. T("ignored") .. "|r")))
      end
      say(T("/tl ignore <name or number>, /tl only <name or number>, /tl channels all"))
    end
  elseif cmd == "ignore" or cmd == "ignorar" or cmd == "only" or cmd == "solo" then
    local key = chanKey(arg)
    local n = tonumber(arg)
    if n then
      for _, c in ipairs(joinedChannels()) do if c.num == n then key = c.key end end
    end
    if key == "" or tonumber(key) then
      say(T("which channel? Example: /tl ignore General"))
    elseif cmd == "ignore" or cmd == "ignorar" then
      db.channelIgnore[key] = (not db.channelIgnore[key]) or nil
      say(T("%s: %s"):format(key, db.channelIgnore[key] and T("ignored") or T("translated")))
    else
      db.channelOnly[key] = (not db.channelOnly[key]) or nil
      say(next(db.channelOnly) and T("translating only: %s"):format(table.concat((function()
        local t = {}; for k in pairs(db.channelOnly) do t[#t + 1] = k end; table.sort(t); return t end)(), ", "))
        or T("translating every channel again."))
    end
  elseif cmd == "friendsonly" then
    db.friendsOnly = not db.friendsOnly
    say(T("whispers from friends only %s"):format(onOff(db.friendsOnly)))
  elseif cmd == "preset" then
    local e = findPreset(arg)
    if e then applyPreset(e.p); say(T("preset: %s."):format(presetLabel(e.name, e.custom)))
    else say(T("no preset called '%s'."):format(arg)) end
  elseif cmd == "all" then
    applyPreset(PRESETS[1].p); say(T("now translating all chat types."))
  elseif cmd == "hold" then
    local n = tonumber(arg)
    if n and n >= 0.03 and n <= 2 then db.hold = n; say(T("hold %ss"):format(n))
    else say(T("hold must be between 0.03 and 2 seconds")) end
  elseif db.groups[cmd] ~= nil then
    db.groups[cmd] = not db.groups[cmd]; say(cmd .. " " .. onOff(db.groups[cmd]))
  else
    status()
  end
  if ns.RefreshConfig then ns.RefreshConfig() end
end

-- Shared with TranslatorUI.lua
ns.GROUPS, ns.PRESETS = GROUPS, PRESETS
ns.applyPreset, ns.activePresetName, ns.saveCustomPreset = applyPreset, activePresetName, saveCustomPreset
ns.togglePin, ns.sendTest, ns.say = togglePin, sendTest, say
ns.isPinned = function() return pinned end
ns.joinedChannels, ns.channelAllowed, ns.toggleChannel = joinedChannels, channelAllowed, toggleChannel
ns.getDB = function() return db end
ns.pending = function()
  local t = {}
  for i = qhead, qtail do t[#t + 1] = queue[i] end
  return t
end

-- Test hook (only used by the offline test harness).
Translator_Test = { encode = encode, paint = paint, clean = clean, cutUtf8 = cutUtf8,
                COLS = COLS, ROWS = ROWS, MAXBYTES = MAXBYTES }
