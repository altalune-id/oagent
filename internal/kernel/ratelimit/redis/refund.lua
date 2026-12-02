-- Gives back one call counted by gcra.lua. KEYS[1] holds the TAT in ms.
-- ARGV: interval ms, now ms (-1 = Redis TIME). Returns 1.
local interval = tonumber(ARGV[1])
local now = tonumber(ARGV[2])
if now < 0 then
  local t = redis.call('TIME')
  now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
end

local tat = tonumber(redis.call('GET', KEYS[1]))
if tat == nil then
  return 1
end

local next_tat = tat - interval
if next_tat <= now then
  redis.call('DEL', KEYS[1])
  return 1
end
redis.call('SET', KEYS[1], next_tat, 'PX', next_tat - now + 1000)
return 1
