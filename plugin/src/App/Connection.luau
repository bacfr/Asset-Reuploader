--!strict
local Connection = {}

local HttpService = game:GetService("HttpService")
local CHUNK_SIZE = 512 * 1024
local MAX_UPLOAD_SIZE = 64 * 1024 * 1024

local function get(port: number): string
    return HttpService:GetAsync(`http://localhost:{port}`)
end

local function post(port: number, path: string, data: string): string
    return HttpService:PostAsync(`http://localhost:{port}{path}`, data)
end

local function checkConnectionStatus(self: Connection)
    local connected, data = pcall(get, self._port)
    if not connected then
        if self.onDisconnect then self.onDisconnect() end
        self:Destroy()
        return
    end

    if self.onDataRecieved then self.onDataRecieved(data :: string) end
    if not self._destroyed then
        self._thread = task.delay(1, checkConnectionStatus, self)
    end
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
    if coroutine.running() ~= self._thread then
        task.cancel(self._thread)
    end
end

type Connection = {
    _port: number,
    _thread: thread,
    _destroyed: boolean,

	onDisconnect: () -> ()?,
	onDataRecieved: (data: string) -> ()?,

	Send: typeof(Send),
	SendReupload: typeof(SendReupload),
    Destroy: typeof(Destroy),
}

function Connection.new(port: number): (Connection?, string?)
    local connected, data = pcall(get :: (number) -> (string), port)
	if not connected then return nil, nil end
	
    local self; self = {
        _port = port,
        _destroyed = false,

        Send = Send,
        SendReupload = SendReupload,
        Destroy = Destroy,
    } :: Connection
    self._thread = task.delay(1, checkConnectionStatus, self)
    
	return self, data ~= "null\n" and (data :: string) or nil
end

return Connection
