--!strict
local AssetIdFilter = require("./AssetIdFilter")
local findExplicitIds = require("./AssetIdFilter/FindExplicitIds")
local Connection = require("./Connection")
local retry = require("./Retry")
local StatusCodes = require("./StatusCodes")
local UiLibrary = require("../UiLibrary")

local MarketplaceService = game:GetService("MarketplaceService")
local ScriptEditorService = game:GetService("ScriptEditorService")
local HttpService = game:GetService("HttpService")

local currentVersion = string.match(script.Parent.Parent.Parent.Version.Value, "^%s*(.-)%s*$") or ""
local busy = false

type ProductInfo = {
    AssetTypeId: number,
    TargetId: number,
    IsNew: boolean,
    Updated: string, -- ISO format
    AssetId: number,
    ProductId: number,
    MinimumMembershipLevel: number,
    Created: string, -- ISO format
    Creator: {
        Name: string,
        CreatorTargetId: number,
        Id: number,
        HasVerifiedBadge: boolean,
        CreatorType: string
    },
    IsLimited: boolean,
    ContentRatingTypeId: number,
    Sales: number,
    IsPublicDomain: boolean,
    Name: string,
    IsForSale: boolean,
    Description: string,
    IconImageAssetId: number,
    IsLimitedUnique: boolean
}

type Request = {
    resultCursor: boolean,
	placeId: number,         
	creatorId: number,       
	ids: { number },             
	defaultPlaceIds: { number }, 
	pluginVersion: string,   
	assetType: string,       
	exportJson: boolean,     
	isGroup: boolean     
}

local function scriptInjectionEnabled()
    local testScript = Instance.new("Script")
	local success = pcall(ScriptEditorService.UpdateSourceAsync, ScriptEditorService, testScript, function() 
		return "" 
	end)
	
	testScript:Destroy()
	return success
end

function getGameInfo(): (boolean, number, number)
    local creatorId, placeId = game.CreatorId, game.PlaceId

    if placeId == 0 then
        return false, creatorId, placeId 
    end

    if creatorId ~= 0 then
        local isGroup =  game.CreatorType == Enum.CreatorType.Group
        return isGroup, creatorId, placeId
    end

    local success, result = retry(3, MarketplaceService.GetProductInfo, MarketplaceService, placeId)
    if not success then
        return false, creatorId, placeId
    end

    local creatorInfo = (result :: ProductInfo).Creator
    local isGroup = creatorInfo.CreatorType == "Group"
    return isGroup, creatorInfo.CreatorTargetId, placeId
end

return function(plugin: Plugin, ui: UiLibrary.Ui, filterOptions: AssetIdFilter.FilterOptions, assetType: "Animation" | "Sound" | "Mesh" | "GamePass", placeArray: { number }?, explicitIds: { number }?)
    if busy then
        ui:Notify("Notification", "Plugin is busy.")
        return 
    end
    busy = true

    if not scriptInjectionEnabled() then
        ui:Notify("Notification", "Plugin needs script injection permission.")
        busy = false
        return
    end

    local isGroup, creatorId, placeId = getGameInfo()
    if placeId == 0 then
        ui:Notify("Notification", "Game needs to be published. Restart place after publishing.")
        busy = false
        return
    elseif creatorId == 0 then
        ui:Notify("Notification", "Failed to get place info. Try again or restart the place.")
        busy = false
        return
    end
    
    local filteredIds = if explicitIds then findExplicitIds(filterOptions.Instances, explicitIds) else AssetIdFilter.filterInstances(filterOptions)
    if next(filteredIds) == nil then
        ui:Notify("Notification", "No ids found.")
        busy = false
        return
    end

    local connection = Connection.new(plugin:GetSetting("Port"))

    -- Animation results may arrive in several polls. Apply them together to
    -- prevent an uploaded ID from being replaced again by a later result.
    local animationResults: { [number]: number } = {}
    local conflictingResults: { [number]: boolean } = {}
    local function applyAnimationResults()
        local pairs = {}
        for oldId, newId in animationResults do
            if not conflictingResults[oldId] then
                table.insert(pairs, { oldId = oldId, newId = newId })
            end
        end
        if #pairs > 0 then AssetIdFilter.replaceIds(filteredIds, pairs) end
        table.clear(animationResults)
        return #pairs
    end

    local function onDataRecieved(data: string)
        local success, result = pcall(HttpService.JSONDecode, HttpService, data)
        if not success then
            if data ~= "done" and data ~= "failed" then return end
            
            local replaced = 0
            if assetType == "Animation" or assetType == "GamePass" then replaced = applyAnimationResults() end
            if data == "failed" then
                ui:Notify("Notification", "Upload could not start. Check the executable for details.")
            elseif assetType == "GamePass" then
                local total = if explicitIds then #explicitIds else #AssetIdFilter.getIdArray(filteredIds)
                ui:Notify("Notification", `Created {replaced} of {total} passes. Missing references were skipped; check the executable for failures.`)
            else
                ui:Notify("Notification", "Finished reuploading all ids.")
            end
            busy = false
            connection:Destroy()
            return
        end

        if type(result) ~= "table" or #result == 0 then return end
        if (assetType == "Animation" or assetType == "GamePass") then
            for _, pair in result :: any do
                if type(pair) ~= "table" then continue end
                local oldId, newId = pair.oldId, pair.newId
                if type(oldId) ~= "number" or type(newId) ~= "number"
                    or not filteredIds[oldId] or newId <= 0 or newId % 1 ~= 0 then continue end
                if animationResults[oldId] and animationResults[oldId] ~= newId then
                    conflictingResults[oldId] = true
                    warn(`Conflicting results for animation {oldId}; leaving it unchanged`)
                else
                    animationResults[oldId] = newId
                end
            end
        else
            AssetIdFilter.replaceIds(filteredIds, result :: any)
            warn(`Replaced {#(result :: any)} ids`)
        end
    end

    connection.onDataRecieved = onDataRecieved
    connection.onDisconnect = function()
        if (assetType == "Animation" or assetType == "GamePass") then applyAnimationResults() end
        ui:Notify("Notification", "Disconnected from localhost. (Try reconnecting)")
        busy = false
    end

    local idArray = AssetIdFilter.getIdArray(filteredIds)
    local request: Request = {
        pluginVersion = currentVersion,
        resultCursor = true,
        creatorId = creatorId,
        isGroup = isGroup,
        assetType = assetType,
        ids = idArray,
        placeId = placeId,
        defaultPlaceIds = placeArray or {},
        exportJson = plugin:GetSetting("ExportJSON")
    }
    
    local success, statusCode = connection:SendReupload(HttpService:JSONEncode(request))
    if not success then
        local message: string = (StatusCodes :: any)[statusCode] or ("Unable to send data to localhost.\n" .. statusCode)
        if assetType == "GamePass" and statusCode == "HTTP 404 (Not Found)" then
            message = "Update the companion executable to a version that supports game passes."
        end
        ui:Notify("Notification", message)

        busy = false
        connection:Destroy()
        return
    end

    ui:Notify("Notification", `Sent {#idArray} ids to localhost.`)

    connection:StartPolling(statusCode)
end
