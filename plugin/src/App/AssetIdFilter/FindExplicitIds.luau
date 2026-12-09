--!strict
-- Find only IDs selected by the user, including older short pass IDs.
return function(instances: { Instance }, ids: { number }): { [number]: { Instance } }
    local targets: { [number]: boolean } = {}
    local results: { [number]: { Instance } } = {}
    for _, id in ids do targets[id] = true end
    local function add(id: number?, instance: Instance)
        if not id or not targets[id] then return end
        if not results[id] then results[id] = {} end
        if not table.find(results[id], instance) then table.insert(results[id], instance) end
    end
    for _, instance in instances do
        local text: string? = nil
        if instance:IsA("LuaSourceContainer") then
            text = instance.Source
        elseif instance:IsA("StringValue") then
            text = instance.Value
        elseif instance:IsA("NumberValue") or instance:IsA("IntValue") then
            add(instance.Value, instance)
        end
        if text then
            for token in string.gmatch(text, "%d+") do add(tonumber(token), instance) end
        end
    end
    return results
end
