local M={}
local hasSocket,socket=pcall(require,"socket.socket")
local hasMime,mime=pcall(require,"mime")
local host,port="127.0.0.1",48158
local setupMessage="Audi Display Manager is offline. Open the optional desktop app to use this screen."
local vehicleId,site,request,inputRequest,pendingInput
local closePending,closeConnection
local nextFrame=0
local lastFrame="0"
local lastMessage

local function closeRequest()
  if request then request.client:close() end
  request=nil
end

local function reset()
  closeRequest()
  if inputRequest then inputRequest.client:close() end
  inputRequest=nil
  vehicleId,site,pendingInput,lastMessage=nil,nil,nil,nil
  nextFrame=0
  lastFrame="0"
end

local function send(vehicle,data)
  data.site=site
  vehicle:queueJSUITexture("@audie5_live_mmc","cockpit.setMediaFrame("..jsonEncode(data)..")")
end

local function status(vehicle,message)
  if lastMessage==message then return end
  lastMessage=message
  send(vehicle,{error=message})
end

local function setOpen(id,provider)
  if provider=="" then
    if vehicleId==id then
      closePending=site
      reset()
    end
    return
  end
  if provider~="browser" and provider~="youtube" and provider~="bilibili" and provider~="music" then return end
  local vehicle=be:getPlayerVehicle(0)
  if not vehicle or vehicle:getID()~=id or vehicle.JBeam~="audie5" then return end
  reset()
  vehicleId,site=id,provider
end

local function input(id,kind,x,y,delta)
  if id~=vehicleId or type(x)~="number" or type(y)~="number" or
    not (x>=0 and x<786 and y>=0 and y<326) then return end
  if kind~="click" and not (site=="browser" and (kind=="back" or kind=="home" or kind=="reload"))
    and not (kind=="scroll" and type(delta)=="number" and math.abs(delta)<=600) then return end
  if kind=="scroll" and pendingInput and pendingInput.type=="scroll" then
    delta=math.max(-600,math.min(600,pendingInput.delta+delta))
  end
  pendingInput={type=kind,x=x,y=y,delta=kind=="scroll" and delta or nil}
end

local function navigate(id,query,typing)
  if id~=vehicleId or type(query)~="string" or #query>256 or not query:match("^[%g ]+$") then return end
  if typing==true and site~="browser" then return end
  pendingInput={type=typing==true and "type" or "search",query=query}
end

local function startRequest(now,provider,body,closing)
  local client,err=socket.tcp()
  if not client then return nil,err end
  client:settimeout(0)
  local connected,reason=client:connect(host,port)
  if not connected and reason~="timeout" and reason~="Operation already in progress" then
    client:close()
    return nil,reason
  end
  local head=closing and "POST /close HTTP/1.0\r\n" or body and "POST /input HTTP/1.0\r\n" or "GET /frame HTTP/1.0\r\n"
  local data=head.."Host: 127.0.0.1:48158\r\nOrigin: local://local\r\nX-Audi-E5: "..provider.."\r\nConnection: close\r\n"
  if not body then data=data.."X-Audi-Frame: "..lastFrame.."\r\n" end
  if body then data=data.."Content-Type: application/json\r\nContent-Length: "..#body.."\r\n" end
  return {client=client,out=data.."\r\n"..(body or ""),offset=1,body="",deadline=now+3}
end

local function exchange(connection,now)
  if now>=connection.deadline then return false,setupMessage end
  local client=connection.client
  if connection.offset<=#connection.out then
    local _,writable=socket.select(nil,{client},0)
    if not writable or #writable==0 then return end
    local sent,err,partial=client:send(connection.out,connection.offset)
    connection.offset=(sent or partial or (connection.offset-1))+1
    if not sent and err~="timeout" then return false,setupMessage end
    if connection.offset<=#connection.out then return end
  end
  local data,err,partial=client:receive(131072)
  connection.body=connection.body..(data or partial or "")
  if #connection.body>131072 then return false,"The helper returned an oversized response." end
  local first,last=connection.body:find("\r\n\r\n",1,true)
  if first then
    local rawHeaders=connection.body:sub(1,first-1)
    local headers=rawHeaders:lower()
    local size=tonumber(headers:match("\r\ncontent%-length:%s*(%d+)"))
    if err=="closed" or (size and #connection.body-last>=size) then
      local body=connection.body:sub(last+1)
      if size and #body~=size then return false,"The local helper returned an incomplete response." end
      local audio=rawHeaders:match("\r\nX%-Audi%-Audio:%s*([%w+/=]+)")
      if audio and #audio>12000 then audio=nil end
      local code=tonumber(headers:match("^http/%d%.%d%s+(%d+)"))

      if code==200 and headers:find("content-type: image/jpeg",1,true) and body:sub(1,2)=="\255\216" then
        lastFrame=headers:match("\r\nx%-audi%-frame:%s*(%d+)") or "0"
        return true,body,audio
      end
      if code==204 then return true,nil,audio end
      if code==403 then return false,setupMessage end
      if (code==502 or code==503) and #body>0 and #body<=200 then return false,body end
      return false,"The local helper returned an invalid response."
    end
  end
  if err and err~="timeout" then return false,setupMessage end
end

local function onUpdate()
  if hasSocket and (closePending or closeConnection) then
    local now=socket.gettime()
    if closePending then
      local provider=closePending
      closePending=nil
      local ok,result=pcall(startRequest,now,provider,nil,true)
      if ok then closeConnection=result end
    end
    if closeConnection then
      local ok,done=pcall(exchange,closeConnection,now)
      if ok and done==nil then return end
      closeConnection.client:close()
      closeConnection=nil
    end
  end
  if not vehicleId then return end
  local vehicle=be:getPlayerVehicle(0)
  if not vehicle or vehicle:getID()~=vehicleId then
    closePending=site
    reset()
    return
  end
  if not hasSocket or not hasMime then
    status(vehicle,"This BeamNG build does not provide the Lua socket connection.")
    return
  end
  local now=socket.gettime()
  if not inputRequest and pendingInput then
    local ok,result=pcall(startRequest,now,site,jsonEncode(pendingInput))
    pendingInput=nil
    if ok then inputRequest=result end
  end
  if inputRequest then
    local ok,done=pcall(exchange,inputRequest,now)
    if not ok or done~=nil then
      inputRequest.client:close()
      inputRequest=nil
    end
  end
  if not request then
    if now<nextFrame then return end
    local ok,result,reason=pcall(startRequest,now,site)
    if not ok or not result then
      local message=tostring(ok and reason or result):lower()
      local denied=message:find("denied",1,true) or message:find("blocked",1,true) or message:find("permission",1,true)
      status(vehicle,denied and "BeamNG denied access to the local helper." or setupMessage)
      nextFrame=now+2
      return
    end
    request=result
  end
  local ok,done,body,audio=pcall(exchange,request,now)
  if not ok then
    done,body=false,"BeamNG could not use the local helper connection."
  end
  if done==nil then return end
  closeRequest()
  if done and (body or audio) then
    lastMessage=nil
    send(vehicle,{jpeg=body and (mime.b64(body)),pcm=audio})
  elseif not done then
    status(vehicle,body)
  end
  nextFrame=now+(done and (lastFrame~="0" and 0 or .045) or 1.0)
end

M.setOpen=setOpen
M.input=input
M.navigate=navigate
M.onUpdate=onUpdate
M.onExtensionUnloaded=function()
  if closeConnection then closeConnection.client:close() end
  closeConnection=nil
  reset()
end
return M
