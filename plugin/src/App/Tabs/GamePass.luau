--!strict
local reuploadIds = require("../ReuploadIds")
local UiLibrary = require("../../UiLibrary")

return function(ui: UiLibrary.Ui, plugin: Plugin)
    local tab = ui:CreateTab("GamePass")
    tab:CreateLabel("New passes are off sale; existing purchases do not transfer.")
    tab:CreateLabel("Selected IDs are replaced in scripts and values.")
    local list
    tab:CreateButton("Recreate and replace", function()
        local ids = {}
        for _, value in list:Get() do table.insert(ids, tonumber(value) :: number) end
        if #ids == 0 then
            ui:Notify("Notification", "Add at least one game pass ID.")
            return
        end
        reuploadIds(plugin, ui, {
            WhitelistedInstances = { "StringValue", "IntValue", "NumberValue", "LuaSourceContainer" },
            Instances = game:GetDescendants(),
        }, "GamePass", nil, ids)
    end)
    list = tab:CreateList()
    list:AddInput("Original game pass ID", function(input)
        if not string.match(input, "^%d+$") then
            ui:Notify("Notification", "Enter a game pass ID.")
            return
        end
        local id = tonumber(input)
        if not id or id < 1 or id > 9007199254740991 then
            ui:Notify("Notification", "Invalid game pass ID.")
            return
        end
        local key = tostring(id)
        if list.elements[key] then return end
        list:CreateElement(key):AddDestroyButton()
    end)
end
