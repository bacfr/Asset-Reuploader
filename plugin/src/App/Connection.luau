--!strict
local Connection = {}

local HttpService = game:GetService("HttpService")
local CHUNK_SIZE = 512 * 1024
local MAX_UPLOAD_SIZE = 64 * 1024 * 1024

local function post(port: number, path: string, data: string): string
    return HttpService:PostAsync(`http://localhost:{port}{path}`, data)
end

local function poll(self: Connection)
    local path = if self._job then `/results?job={self._job}&cursor={self._cursor}` else "/"
    local ok, data = pcall(HttpService.GetAsync, HttpService, `http://localhost:{self._port}{path}`, true)
    if self._destroyed then return end
    if ok and self._job then
        local decoded, result = pcall(HttpService.JSONDecode, HttpService, data)
        ok = decoded and type(result) == "table" and type(result.items) == "table"
            and type(result.cursor) == "number" and result.cursor == self._cursor + #result.items
        if ok then
            if self.onDataRecieved then
                if #result.items > 0 then
                    -- Acknowledge only after the callback consumed this page.
                    self.onDataRecieved(HttpService:JSONEncode(result.items))
                end
                if result.state == "done" or result.state == "failed" then self.onDataRecieved(result.state) end
            end
            self._cursor = result.cursor
        end
    elseif ok and self.onDataRecieved then
        self.onDataRecieved(data :: string)
    end
    if self._destroyed then return end
    self._failures = if ok then 0 else self._failures + 1
    if self._failures >= 5 then
        if self.onDisconnect then self.onDisconnect() end
        self:Destroy()
    else
        self._thread = task.delay(if ok then 1 else math.min(2 ^ self._failures, 8), poll, self)
    end
end

local function StartPolling(self: Connection, response: string)
    -- Older companions return an empty body and still support legacy polling.
    if self._destroyed or self._thread then return end
    self._job = if #response == 32 and string.match(response, "^%x+$") then response else nil
    self._thread = task.delay(0, poll, self)
end

local function Send(self: Connection, path: string, JSON: string): (boolean, string)
    local success, response = pcall(post, self._port, path, JSON)
    return success :: boolean, response :: string
end

local function SendReupload(self: Connection, data: string): (boolean, string)
    if #data > MAX_UPLOAD_SIZE then
        return false, "Upload exceeds the 64 MB limit."
    end
    if #data <= CHUNK_SIZE then
        return self:Send("/reupload", data)
    end

    local started, id = self:Send("/reupload/chunks/start", tostring(#data))
    if not started then
        if id == "HTTP 404 (Not Found)" then
            return false, "Update the executable to send large uploads."
        end
        return false, id
    end

    for offset = 1, #data, CHUNK_SIZE do
        if self._destroyed then
            self:Send(`/reupload/chunks/abort?id={id}`, "")
            return false, "Disconnected from localhost."
        end
        local index = math.floor((offset - 1) / CHUNK_SIZE)
        local path = `/reupload/chunks/part?id={id}&index={index}`
        local sent, err = self:Send(path, string.sub(data, offset, offset + CHUNK_SIZE - 1))
        if not sent then
            self:Send(`/reupload/chunks/abort?id={id}`, "")
            return false, err
        end
    end

    if self._destroyed then
        self:Send(`/reupload/chunks/abort?id={id}`, "")
        return false, "Disconnected from localhost."
    end
    local committed, result = self:Send(`/reupload/chunks/commit?id={id}`, "")
    if not committed then
        self:Send(`/reupload/chunks/abort?id={id}`, "")
    end
    return committed, result
end

local function Destroy(self: Connection)
    if self._destroyed then return end
    self._destroyed = true
    local thread = self._thread
    if thread and coroutine.running() ~= thread then
        task.cancel(thread)
    end
end

type Connection = {
    _port: number,
    _thread: thread?,
    _job: string?,
    _cursor: number,
    _failures: number,
    _destroyed: boolean,

	onDisconnect: (() -> ())?,
	onDataRecieved: ((data: string) -> ())?,

	Send: typeof(Send),
	SendReupload: typeof(SendReupload),
    Destroy: typeof(Destroy),
    StartPolling: typeof(StartPolling),
}

function Connection.new(port: number): Connection
    return {
        _port = port,
        _destroyed = false,
        _cursor = 0,
        _failures = 0,
        Send = Send,
        SendReupload = SendReupload,
        Destroy = Destroy,
        StartPolling = StartPolling,
    }
end

return Connection
