"""Run with: python3 tests/animation_replacement_test.py /path/to/luau

Executes the actual plugin modules with small Studio API mocks.
"""
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]

def replacement_harness():
    p = Path('plugin/src/App')
    waitgroup = (p / 'WaitGroup.luau').read_text()
    change = (p / 'AssetIdFilter/ChangeIds.luau').read_text()
    change = change.replace('local ApiDump = require("../ApiDump")', 'local ApiDump = {}').replace('local retry = require("../Retry")', 'local retry = function() end').replace('local WaitGroup = require("../WaitGroup")', 'local WaitGroup = TestWaitGroup')
    harness = '''
    local queue = {}
    local task = {}
    function task.spawn(f) table.insert(queue, coroutine.create(f)) end
    local ScriptEditorService = {}
    function ScriptEditorService:UpdateSourceAsync(instance, callback)
        instance.Source = callback(instance.Source)
    end
    local game = {}
    function game:GetService(name)
        if name == "ScriptEditorService" then return ScriptEditorService end
        return {}
    end
    function warn(...) error("unexpected warning") end
    local TestWaitGroup = (function()
    ''' + waitgroup + '''
    end)()
    local changeIds = (function()
    ''' + change + '''
    end)()
    local function instance(class, value)
        local result = {ClassName = class, Value = value, Source = value}
        function result:IsA(name)
            return self.ClassName == name or (name == "LuaSourceContainer" and self.ClassName == "Script")
        end
        return result
    end
    local scriptInstance = instance("Script", "a=1234567; b=2345678; c=12345678")
    local stringInstance = instance("StringValue", "1234567 2345678 12345678")
    local numberInstance = instance("NumberValue", 1234567)
    local laterNumberEdit = instance("IntValue", 1234567)
    local animation = instance("Animation", "")
    animation.AnimationId = "rbxassetid://1234567"
    local filtered = {
        [1234567] = {scriptInstance, stringInstance, numberInstance, laterNumberEdit, animation},
        [2345678] = {scriptInstance, stringInstance},
    }
    local finished = false
    local job = coroutine.create(function()
        changeIds(filtered, {{oldId=1234567,newId=2345678}, {oldId=2345678,newId=3456789}})
        finished = true
    end)
    assert(coroutine.resume(job))
    assert(not finished, "replacement returned before scheduled writes finished")
    scriptInstance.Source ..= "; later_edit=42"
    laterNumberEdit.Value = 9999999
    while #queue > 0 do
        local thread = table.remove(queue, 1)
        local ok, err = coroutine.resume(thread)
        assert(ok, tostring(err))
    end
    assert(finished, "replacement did not finish")
    assert(scriptInstance.Source == "a=2345678; b=3456789; c=12345678; later_edit=42", scriptInstance.Source)
    assert(stringInstance.Value == "2345678 3456789 12345678", stringInstance.Value)
    assert(numberInstance.Value == 2345678)
    assert(laterNumberEdit.Value == 9999999)
    assert(animation.AnimationId == "rbxassetid://2345678")
    print("replacement behavior passed")
    '''
    return harness


def reupload_harness():
    s=Path('plugin/src/App/ReuploadIds.luau').read_text().replace('local findExplicitIds = require("./AssetIdFilter/FindExplicitIds")', 'local findExplicitIds = function() return filtered end')
    s=s.replace('local AssetIdFilter = require("./AssetIdFilter")','local AssetIdFilter = testFilter').replace('local Connection = require("./Connection")','local Connection = testConnection').replace('local retry = require("./Retry")','local retry = function() return false end').replace('local StatusCodes = require("./StatusCodes")','local StatusCodes = {}').replace('local UiLibrary = require("../UiLibrary")','local UiLibrary = {}')
    h='''
    local writes = {}
    local filtered = {[1234567] = {{}}, [2345678] = {{}}}
    local testFilter = {}
    function testFilter.filterInstances() return filtered end
    function testFilter.getIdArray() return {1234567,2345678} end
    function testFilter.replaceIds(_, pairs) table.insert(writes, pairs) end
    local currentConnection
    local testConnection = {}
    function testConnection.new()
        currentConnection = {destroyed = false}
        function currentConnection:SendReupload(data)
            assert(data == "encoded request")
            return true, ""
        end
        function currentConnection:Destroy() self.destroyed = true end
        function currentConnection:StartPolling() end
        return currentConnection
    end
    local script = {Parent = {Parent = {Parent = {Version = {Value = " 1.8\\n"}}}}}
    local Enum = {CreatorType = {Group = "Group"}}
    local Instance = {}
    function Instance.new() return {Destroy = function() end} end
    local services = {
        ScriptEditorService = {UpdateSourceAsync = function() end},
        MarketplaceService = {},
        HttpService = {JSONEncode = function(_, request)
            assert(request.pluginVersion == "1.8")
            return "encoded request"
        end},
    }
    function services.HttpService:JSONDecode(data)
        if data == "first" then return {{oldId=1234567,newId=2345678}} end
        if data == "second" then return {{oldId=2345678,newId=3456789}} end
        if data == "conflict" then return {{oldId=1234567,newId=4567890}} end
        if data == "bad" then return {false, {oldId=1234567,newId=-1}} end
        error("not JSON")
    end
    local game = {CreatorId = 1, PlaceId = 1, CreatorType = "User"}
    function game:GetService(name) return services[name] end
    function warn(...) end
    local plugin = {GetSetting = function() return false end}
    local ui = {Notify = function() end}
    local reupload = (function()
    ''' + s + '''
    end)()
    reupload(plugin, ui, {}, "Animation")
    currentConnection.onDataRecieved("first")
    currentConnection.onDataRecieved("second")
    assert(#writes == 0, "results applied before completion")
    currentConnection.onDataRecieved("done")
    assert(#writes == 1 and #writes[1] == 2)
    local found = {}
    for _, pair in writes[1] do found[pair.oldId] = pair.newId end
    assert(found[1234567] == 2345678 and found[2345678] == 3456789)
    assert(currentConnection.destroyed)
    writes = {}
    reupload(plugin, ui, {}, "Animation")
    currentConnection.onDataRecieved("first")
    currentConnection.onDataRecieved("conflict")
    currentConnection.onDataRecieved("second")
    currentConnection.onDataRecieved("bad")
    currentConnection.onDisconnect()
    assert(#writes == 1 and #writes[1] == 1)
    assert(writes[1][1].oldId == 2345678 and writes[1][1].newId == 3456789)
    writes = {}
    reupload(plugin, ui, {Instances = {}}, "GamePass", nil, {1234567, 2345678})
    currentConnection.onDataRecieved("first")
    currentConnection.onDataRecieved("second")
    assert(#writes == 0, "pass results applied before completion")
    currentConnection.onDataRecieved("done")
    assert(#writes == 1 and #writes[1] == 2)
    print("animation and game pass result handling passed")
    '''
    return h


def gamepass_scan_harness():
    source = Path("plugin/src/App/AssetIdFilter/FindExplicitIds.luau").read_text()
    return r'''
local scan = (function()
''' + source + r'''
end)()
local function item(class, value)
    local object = { ClassName = class, Value = value, Source = value }
    function object:IsA(kind)
        return self.ClassName == kind or (kind == "LuaSourceContainer" and self.ClassName == "Script")
    end
    return object
end
local script = item("Script", "x=123; y=1234; z=123; other=234")
local value = item("IntValue",123)
local text = item("StringValue", "123 and 234")
local result = scan({script, value, text}, {123, 1234})
assert(#result[123] == 3 and #result[1234] == 1)
assert(result[234] == nil)
print("game pass scan passed")
'''


def connection_harness():
    source = Path("plugin/src/App/Connection.luau").read_text()
    return r'''
local queue = {}
local task = {}
function task.delay(_, callback, arg)
    local thread = coroutine.create(function() callback(arg) end)
    table.insert(queue, thread)
    return thread
end
function task.cancel(thread) coroutine.close(thread) end
local gets = {}
local HttpService = {}
function HttpService:GetAsync(url)
    local cursor = url:match("&cursor=(%d+)")
    table.insert(gets, cursor or "legacy")
    if #gets == 1 then error("temporary network failure") end
    return if cursor == "0" then "page" else "done"
end
function HttpService:JSONDecode(data)
    if data == "page" then return {items = {{oldId=123,newId=456}}, cursor = 1} end
    return {items = {}, cursor = 1, state = "done"}
end
function HttpService:JSONEncode(items)
    assert(#items == 1 and items[1].newId == 456)
    return "items"
end
local posts = {}
function HttpService:PostAsync(url, body)
    local route = url:match("http://localhost:1234(.*)")
    table.insert(posts, {route = route, body = body})
    if route == "/reupload/chunks/start" then return "upload-id" end
    return "ok"
end
local game = {}
function game:GetService() return HttpService end
local Connection = (function()
''' + source + r'''
end)()
local connection = Connection.new(1234)
local chunkSize = 512 * 1024
local payload = string.rep("a", chunkSize) .. "last chunk"
assert(connection:SendReupload(payload))
assert(#posts == 4)
assert(posts[1].route == "/reupload/chunks/start" and posts[1].body == tostring(#payload))
assert(posts[2].route == "/reupload/chunks/part?id=upload-id&index=0")
assert(posts[3].route == "/reupload/chunks/part?id=upload-id&index=1")
assert(#posts[2].body == chunkSize and posts[2].body .. posts[3].body == payload)
assert(posts[4].route == "/reupload/chunks/commit?id=upload-id")
local consumed = {}
connection.onDataRecieved = function(data)
    table.insert(consumed, data)
    if data == "done" then connection:Destroy() end
end
connection:StartPolling(string.rep("a", 32))
while #queue > 0 do
    local running = table.remove(queue, 1)
    local ok, err = coroutine.resume(running)
    assert(ok, tostring(err))
end
assert(table.concat(gets, ",") == "0,0,1", "cursor must advance only on successful polls")
assert(table.concat(consumed, ",") == "items,done")
connection:Destroy()
print("connection cleanup passed")
'''


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("provide the path to the Luau CLI")
    import os
    os.chdir(ROOT)
    with tempfile.TemporaryDirectory() as directory:
        for name, source in (("replacement", replacement_harness()), ("reupload", reupload_harness()), ("connection", connection_harness()), ("gamepass_scan", gamepass_scan_harness())):
            path = Path(directory) / f"{name}.luau"
            path.write_text(source)
            subprocess.run([sys.argv[1], str(path)], check=True)
