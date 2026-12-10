local M = {type = "auxiliary"}

local htmlTexture = require("htmlTexture")
local main = "@audie5_live_mmc"
local cluster = "@audie5_live_cluster"
local avatar = "@audie5_live_avatar"
local lastAvatarOn, avatarVisible
local avatarGlowHold = 0
-- Hold the video material through the fade and final texture refresh.
local avatarFadeHold = 0.42
local ambientDash="@audie5_ambient_dash"
local ambientTrim="@audie5_ambient_trim"
local ambientOpen,ambientReturn,ambientPreset,lastAmbientPreset
local ambientDefault,ambientCount=3,15
local hud = "@audie5_windshield_hud"
local hasHud, lastHudOn
local pageOrder = {"home", "apps", "media"}
local parkingViews = {front=true, rear=true, left=true, right=true, orbit=true}
local parkingView, parkingOpen, reverseWas, parkingTimer, parkingRequested
local cameraMounts, cameraFaults
local driverAlerts
local selfPark, parkTicket = nil,0
local mountPairs = {
  front = {{"fb1","fb1l"}, {"fb1","fb1r"}, {"fb1","fb2"}, {"fb1","f15"}, {"fb1","f15r"}, {"fb1","f15l"}, {"fb1","f17"}},
  rear = {{"rb2","rb2l"}, {"rb2","rb2r"}, {"rb2","rb1"}, {"rb2","r7"}},
  left = {{"p8l","p7l"}, {"p8l","p6l"}, {"p8l","rf3l"}},
  right = {{"p8r","p7r"}, {"p8r","p6r"}, {"p8r","rf3r"}},
}
local root = "local://local/vehicles/audie5/cockpit/"
local updateTimer, worldTimer, mapTimer = 0, 0, 0
local wheelTimer,lastWheelAngle=0,nil
local mapRequests = 0
local world = {}
local page, quick, theme, brightness, volume, track, playing, appsOpen
local mapDriveRequest,mapDriveActive
local roofSamples = 0
local pressedTile
local favorites = {false,false,false}
local dark = false
local maneuvering = false
local roadDirty = true
local worldAge,roadAge = math.huge,math.huge
local assistUp = vec3(0,0,1)

local source = "audie5Assist"
local axes = {"steering","throttle","brake"}
local assistance = {active=false}
local manual = {}
local assistSignal

local function recordManualInput()
  for _, axis in ipairs(axes) do
    local state = input.state[axis]
    if state and state.source ~= source then
      manual[axis]={state.val or 0,state.filter or FILTER_DIRECT,state.angle,state.lockType,state.osClockHP,state.source or "local"}
    end
  end
end

local function driverInput(axis)
  return manual[axis] and manual[axis][1] or 0
end

local function stopAssist()
  mapDriveRequest,mapDriveActive=nil,nil
  if not assistance.active then return end
  for _, axis in ipairs(axes) do
    if input.state[axis] and input.state[axis].source == source then
      local state = manual[axis] or {0,FILTER_DIRECT,nil,nil,nil,"local"}
      input.event(axis,state[1],state[2],state[3],state[4],state[5],state[6])
    end
  end
  if assistSignal then assistSignal(assistance,0) end
  assistance={active=false}
end

local function projectToLine(x,y,ax,ay,bx,by)
  local dx,dy=bx-ax,by-ay
  local square=dx*dx+dy*dy
  local t=square>.001 and clamp(((x-ax)*dx+(y-ay)*dy)/square,0,1) or 0
  return t,x-ax-dx*t,y-ay-dy*t
end

local function laneEnd(section,lane,endpoint)
  local ai=endpoint and 3 or 1
  local ni=endpoint and 7 or 5
  local low,high=section[14],section[15]
  if not low or low<1 then return end
  local i=math.min(low+lane,high)
  local ratio=(2*i-1)/section[9]-1
  return {section[ai]+section[ni]*ratio,section[ai+1]+section[ni+1]*ratio}
end

local function lanePlan(road,p,forward,offset,changing)
  local sampleIndex=road.mainIndex
  if not sampleIndex then return end
  local right=forward:cross(assistUp)
  local px=p.x+right.x*(road.shiftX or 0)+forward.x*(road.shiftY or 0)
  local py=p.y+right.y*(road.shiftX or 0)+forward.y*(road.shiftY or 0)
  -- one GE tick can skip a few short edges
  local index,section,score
  for i=math.max(1,sampleIndex-3),math.min(road.mainCount,sampleIndex+12) do
    local candidate=road.segments[i]
    local dx,dy=candidate[3]-candidate[1],candidate[4]-candidate[2]
    local span=dx*dx+dy*dy
    if span>.02 and candidate[14] and candidate[14]>0 then
      local angle=(dx*forward.x+dy*forward.y)/math.sqrt(span)
      local t,x,y=projectToLine(px,py,candidate[1],candidate[2],candidate[3],candidate[4])
      local along=math.abs((x*dx+y*dy)/math.sqrt(span))
      local z=(candidate[16] or p.z)+((candidate[17] or p.z)-(candidate[16] or p.z))*t
      local elevation=math.abs(p.z-z)
      local error=x*x+y*y+4*along*along+(1-angle)*15+elevation^2+.08*math.abs(i-sampleIndex)
      if angle>.58 and along<5 and elevation<3.8 and (not score or error<score) then
        index,section,score=i,candidate,error
      end
    end
  end
  if not section then return end
  local t,ex,ey=projectToLine(px,py,section[1],section[2],section[3],section[4])
  local dx,dy=section[3]-section[1],section[4]-section[2]
  local length=math.sqrt(dx*dx+dy*dy)
  if length<.1 or (dx*forward.x+dy*forward.y)/length<.63 then return end
  local nx=section[5]+(section[7]-section[5])*t
  local ny=section[6]+(section[8]-section[6])*t
  local widthSquared=nx*nx+ny*ny
  if widthSquared<.5 then return end
  local ratio=(ex*nx+ey*ny)/widthSquared
  local laneFloat=(ratio+1)*section[9]*.5
  if math.abs(ratio)>1.16 or laneFloat < section[14]-1.18 or laneFloat > section[15]+.18 then return end
  local lane=offset or clamp(math.floor(laneFloat)+1,section[14],section[15])-section[14]
  local a,b=laneEnd(section,lane,false),laneEnd(section,lane,true)
  local progress,offX,offY=projectToLine(px,py,a[1],a[2],b[1],b[2])
  if offset and not changing and offX*offX+offY*offY > math.min(3.6,widthSquared^0.5+.75)^2 then return end
  local z=(section[16] or 0)+((section[17] or 0)-(section[16] or 0))*progress
  local plan={{a[1]+(b[1]-a[1])*progress,a[2]+(b[2]-a[2])*progress,0,section[13],z}}
  local total,terminal=0,true
  for i=index,road.mainCount do
    local current=road.segments[i]
    local endpoint=laneEnd(current,lane,true)
    if not endpoint then break end
    local following=road.segments[i+1]
    if i<road.mainCount and following then
      local nextStart=laneEnd(following,lane,false)
      if not nextStart then break end
      endpoint[1],endpoint[2]=(endpoint[1]+nextStart[1])*.5,(endpoint[2]+nextStart[2])*.5
    end
    local last=plan[#plan]
    local vx,vy=endpoint[1]-last[1],endpoint[2]-last[2]
    local step=math.sqrt(vx*vx+vy*vy)
    if step>.15 then
      total=total+step
      endpoint[3],endpoint[4],endpoint[5]=total,current[13],current[17] or 0
      plan[#plan+1]=endpoint
    end
    if total>205 and i<road.mainCount then terminal=false break end
  end
  if #plan<2 or total<2 then return end
  return plan,px,py,lane,section[13],terminal,index,section[15]-section[14]
end

local function pointAlong(plan,distance)
  local a=plan[1]
  for i=2,#plan do
    local b=plan[i]
    if distance<=b[3] then
      local t=clamp((distance-a[3])/(b[3]-a[3]),0,1)
      return a[1]+(b[1]-a[1])*t,a[2]+(b[2]-a[2])*t
    end
    a=b
  end
  return a[1],a[2]
end

local function trackedLead(plan,traffic,egoLength,age)
  local lead
  for _, entry in ipairs(traffic or {}) do
    if entry.vx and entry.vy and entry.wx and entry.wy and entry.fx and entry.fy then
      local x,y=entry.wx+entry.vx*age,entry.wy+entry.vy*age
      local best
      for i=2,#plan do
        local a,b=plan[i-1],plan[i]
        local t,ex,ey=projectToLine(x,y,a[1],a[2],b[1],b[2])
        local error=ex*ex+ey*ey
        local distance=a[3]+(b[3]-a[3])*t
        local span=b[3]-a[3]
        local dx,dy=(b[1]-a[1])/span,(b[2]-a[2])/span
        local roadZ=a[5]+(b[5]-a[5])*t
        if distance>1.1 and distance<115 and dx*entry.fx+dy*entry.fy>.60 and
            (not entry.wz or math.abs(entry.wz-roadZ)<3) and error < clamp((entry.width or 1.9)*.62,1.05,1.45)^2 and (not best or error<best.error) then
          best={id=entry.id,error=error,distance=distance,gap=distance-(egoLength+(entry.length or 4.5))*.5,
            speed=math.max(0,dx*entry.vx+dy*entry.vy)}
        end
      end
      if best and (not lead or best.distance<lead.distance) then lead=best end
    end
  end
  return lead
end

local function previewSpeed(plan,limit)
  local target=limit
  for i=2,#plan do
    local a,b,c=plan[i-1],plan[i],plan[i+1]
    local upcoming=b[4]
    if upcoming and upcoming>2 then
      target=math.min(target,math.sqrt(upcoming^2+3.5*a[3]))
    end
    if c and b[3]-a[3]>.5 and c[3]-b[3]>.5 then
      local ux,uy,vx,vy=b[1]-a[1],b[2]-a[2],c[1]-b[1],c[2]-b[2]
      local span=((b[3]-a[3])+(c[3]-b[3]))*.5
      local angle=math.abs(math.atan2(ux*vy-uy*vx,ux*vx+uy*vy))
      if angle>.015 then
        target=math.min(target,math.sqrt(2.1*span/angle+3.6*math.max(0,b[3]-3)))
      end
    end
  end
  return target
end

local function rawSignal(e)
  if (e.hazard_enabled or 0)>0 then return 0 end
  if e.signal_left_input==1 then return 1 end
  if e.signal_right_input==1 then return -1 end
  return 0
end

assistSignal=function(state,direction)
  if direction==state.autoSignal then return end
  local e=electrics.values
  if (e.hazard_enabled or 0)>0 then state.autoSignal=0 return end
  local previous=state.autoSignal
  if previous and previous~=0 and rawSignal(e)==previous then
    local setter=previous==1 and electrics.set_left_signal or electrics.set_right_signal
    if setter then setter(false,false) end
  end
  state.autoSignal=0
  if direction~=0 and rawSignal(e)==0 then
    local setter=direction==1 and electrics.set_left_signal or electrics.set_right_signal
    if setter then setter(true,false) state.autoSignal=direction end
  end
end

local function nextTurn(road,px,py,index)
  local distance=0
  for i=index,road.mainCount do
    local s=road.segments[i]
    local ax,ay=s[1],s[2]
    if i==index then
      local t=projectToLine(px,py,ax,ay,s[3],s[4])
      ax,ay=ax+(s[3]-ax)*t,ay+(s[4]-ay)*t
    end
    distance=distance+math.sqrt((s[3]-ax)^2+(s[4]-ay)^2)
    if s[18] and s[18]~=0 then return s[18],distance,s[20] end
    if distance>120 then break end
  end
  return 0,math.huge,nil
end

local function laneClear(target,traffic,px,py,speed,age,egoLength)
  if not target or not traffic or age>.34 then return false end
  local a,b=target[1],target[2]
  if not b then return false end
  local dx,dy=b[1]-a[1],b[2]-a[2]
  local span=math.sqrt(dx*dx+dy*dy)
  if span<.15 then return false end
  dx,dy=dx/span,dy/span
  local leadDistance=math.max(10,speed*1.08)
  for _,car in ipairs(traffic) do
    if car.wx and car.wy and (not car.wz or math.abs(car.wz-a[5])<2.8) then
      local length=car.length or 4.6
      local front=math.max(0,(length+egoLength)*.5)
      local width=clamp((car.width or 1.9)*.55+.7,1.5,2.35)
      for _, seconds in ipairs({age,age+.65,age+1.35,age+2.2}) do
        local x=car.wx+(car.vx or 0)*seconds
        local y=car.wy+(car.vy or 0)*seconds
        local along=(x-px)*dx+(y-py)*dy-speed*(seconds-age)
        local across=math.abs((x-a[1])*dy-(y-a[2])*dx)
        local rearDistance=math.max(9,((car.vx or 0)*dx+(car.vy or 0)*dy-speed)*2.1)
        if across<width and along<leadDistance+front and along>-rearDistance-front then return false end
      end
    end
  end
  return true
end

local function crossingTraffic(plan,traffic,distance,speed)
  if distance>24 then return false end
  local x,y=pointAlong(plan,distance)
  local first=plan[1][5]
  for _,car in ipairs(traffic or {}) do
    if car.wx and car.wy and (not car.wz or math.abs(car.wz-first)<2.8) then
      local vx,vy=car.vx or 0,car.vy or 0
      local mag=math.sqrt(vx*vx+vy*vy)
      if mag>2.5 then
        local t=clamp(((x-car.wx)*vx+(y-car.wy)*vy)/(mag*mag),0,4.1)
        local close=math.sqrt((car.wx+vx*t-x)^2+(car.wy+vy*t-y)^2)
        if close<3.8 and t<math.max(3.2,distance/math.max(4,speed)+1.6) then return true end
      end
    end
  end
  return false
end

local function blendedPlan(old,new,change)
  local limit=math.min(old[#old][3],new[#new][3])
  local guide={}
  local j=0
  while j<=limit do
    local factor=clamp((change.travel+j)/change.span,0,1)
    factor=factor*factor*(3-2*factor)
    local x,y=pointAlong(old,j)
    local nx,ny=pointAlong(new,j)
    local edge=old[1]
    for i=2,#old do
      if old[i][3]>j then break end
      edge=old[i]
    end
    guide[#guide+1]={x+(nx-x)*factor,y+(ny-y)*factor,j,edge[4],edge[5]}
    j=j+4
  end
  return #guide>=2 and guide or old
end

local function recallGuide(points,px,py,forward)
  local nearest
  for i=2,#points do
    local a,b=points[i-1],points[i]
    local dx,dy=b[1]-a[1],b[2]-a[2]
    local span=math.sqrt(dx*dx+dy*dy)
    if span>.1 and (dx*forward.x+dy*forward.y)/span>.53 then
      local t,x,y=projectToLine(px,py,a[1],a[2],b[1],b[2])
      local off=x*x+y*y
      if off<2.2^2 and (not nearest or off<nearest.off) then
        nearest={i=i,t=t,off=off}
      end
    end
  end
  if not nearest then return end
  local a,b=points[nearest.i-1],points[nearest.i]
  local t=nearest.t
  local start=a[3]+(b[3]-a[3])*t
  if points[#points][3]-start<5 then return end
  local guide={{a[1]+(b[1]-a[1])*t,a[2]+(b[2]-a[2])*t,0,b[4],a[5]+(b[5]-a[5])*t}}
  for i=nearest.i,#points do
    local q=points[i]
    if q[3]-start>.18 then guide[#guide+1]={q[1],q[2],q[3]-start,q[4],q[5]} end
  end
  return guide
end

local function startAssist()
  if selfPark then return false end
  if assistance.active then return true end
  local e=electrics.values
  local gear=tostring(e.gear or ""):sub(1,1):upper()
  if not playerInfo.anyPlayerSeated or gear~="D" or (e.ignitionLevel or 0)<2 or ai.isDriving()
      or (e.parkingbrake or 0)>.1 or roadAge>.48 then return end
  recordManualInput()
  if driverInput("brake")>.06 then return end
  local plan,_,_,lane=lanePlan(world.road or {},obj:getPosition(),obj:getDirectionVector():z0():normalized())
  if not plan or plan[#plan][3]<6 then return end
  local speed=math.abs(e.airspeed or e.wheelspeed or 0)
  assistance={active=true,lane=lane,speedCap=clamp(math.max(speed,16.67),6,45),
    steer=e.steering_input or 0,acceleration=0,time=0,initialSteering=driverInput("steering"),initialThrottle=driverInput("throttle"),takeover=0,rawSignal=0,autoSignal=0,cooldown=0}
  return true
end

local function toggleAssist()
  if selfPark then return end
  mapDriveRequest=nil
  if assistance.active then stopAssist() else startAssist() end
end

local function mapAssistReady(request,routeReady)
  local allowed=mapDriveRequest==request
  if allowed then mapDriveRequest=nil end
  local started=allowed and routeReady and page=="map" and startAssist() or false
  if started then mapDriveActive=true end
  htmlTexture.call(main,"cockpit.setMapAssist",{request=request,started=started})
end

local function updateAssist(dt,p,forward,speed,gear,e)
  if not assistance.active then return end
  recordManualInput()
  local state=assistance
  state.time=state.time+dt
  state.cooldown=math.max(0,state.cooldown-dt)
  local raw=rawSignal(e)
  if raw~=0 and raw~=state.rawSignal and raw~=state.autoSignal then
    state.requested=raw
    state.requestAge=0
    state.manualTurnKey=nil
  elseif raw==0 and state.rawSignal~=0 and state.rawSignal~=state.autoSignal and not state.change then
    state.requested=nil
    state.manualTurnKey=nil
  end
  state.rawSignal=raw
  if state.requested then state.requestAge=(state.requestAge or 0)+dt end
  local driverSteer=driverInput("steering")
  local steerState=manual.steering
  local angle=steerState and steerState[3] or 0
  local physical=angle>0 and driverSteer*angle/1120 or driverSteer
  local driverDifference=math.abs(physical-state.steer)
  local moved=math.abs(driverSteer)>.07 and math.abs(driverSteer-state.initialSteering)>.055
  if moved and driverDifference>.065 then state.takeover=state.takeover+dt else state.takeover=0 end
  local pedal=driverInput("throttle")
  if pedal<.09 then state.initialThrottle=0 end
  if not playerInfo.anyPlayerSeated or ai.isDriving() or gear~="D" or (e.ignitionLevel or 0)<2
      or (e.parkingbrake or 0)>.1 or driverInput("brake")>.06 or worldAge>2.4 or roadAge>2.7
      or (state.time>.65 and pedal>math.max(.18,state.initialThrottle+.12))
      or (moved and driverDifference>.15) or state.takeover>.11 then
    stopAssist()
    return
  end
  forward=forward:z0():normalized()
  local road=world.road or {}
  local nav=world.navigation
  local navigating=nav and (nav.pending or nav.destination~=nil)
  if navigating then state.followingDestination=true end
  local arrivalPin=road.routeActive and nav and nav.destination or state.arrival
  if not state.arrived and arrivalPin and speed<.4
      and (arrivalPin[1]-p.x)^2+(arrivalPin[2]-p.y)^2<=7^2 then
    state.arrived=true
    driverAlerts.arrivalNotice=1
  end
  local function holdForRoute()
    state.steer=state.steer*math.max(0,1-dt*1.8)
    local desired=clamp(speed*.09,.20,.48)
    state.routeBrake=math.min(desired,(state.routeBrake or 0)+dt*.85)
    state.change,state.guide=nil,nil
    state.display={waitingForRoute=true}
    assistSignal(state,0)
    input.event("steering",state.steer,"FILTER_AI",nil,nil,nil,source)
    input.event("throttle",0,"FILTER_AI",nil,nil,nil,source)
    input.event("brake",state.routeBrake,"FILTER_AI",nil,nil,nil,source)
  end
  if navigating and (not road.routeActive or road.routePending) then
    holdForRoute()
    return
  elseif state.followingDestination and not navigating then
    local pin=state.arrival
    if not pin or (pin[1]-p.x)^2+(pin[2]-p.y)^2>14^2 then
      holdForRoute()
      return
    end
  end
  local plan,px,py,_,limit,terminal,index,maxLane=lanePlan(road,p,forward,state.lane,state.change~=nil)
  if not plan and roadAge<.55 then
    local nearby,x,y,newLane,newLimit,atEnd,newIndex,legal=lanePlan(road,p,forward,nil)
    if nearby then
      plan,px,py,limit,terminal,index,maxLane=nearby,x,y,newLimit,atEnd,newIndex,legal
      state.lane,state.change=newLane,nil
    end
  end
  local memory=false
  if navigating and not plan then holdForRoute() return end
  state.routeBrake=nil
  if not plan then
    state.missing=(state.missing or 0)+dt
    if state.guide and not state.change and state.missing<1.3 then
      local shiftX,shiftY=road.shiftX or 0,road.shiftY or 0
      px,py=p.x+forward.y*shiftX+forward.x*shiftY,p.y-forward.x*shiftX+forward.y*shiftY
      plan=recallGuide(state.guide,px,py,forward)
      if plan then
        memory,limit,maxLane=true,plan[1][4],state.lane
      end
    end
  else
    state.missing=0
  end
  if not plan then
    if state.missing>1.8 then stopAssist() return end
    state.steer=state.steer*math.max(0,1-dt*1.55)
    state.acceleration=math.min(0,state.acceleration)
    input.event("steering",state.steer,"FILTER_AI",nil,nil,nil,source)
    input.event("throttle",0,"FILTER_AI",nil,nil,nil,source)
    input.event("brake",0,"FILTER_AI",nil,nil,nil,source)
    return
  end
  if state.lane>maxLane then state.lane=maxLane end
  if not limit or limit<2 or limit>75 then limit=state.speedCap end
  local turn,turnDistance,turnKey=0,math.huge,nil
  if index then turn,turnDistance,turnKey=nextTurn(road,px,py,index) end
  if state.requested and turn==state.requested and turnDistance<58 then
    state.manualTurnKey=turnKey
    if turnDistance<11 then state.manualTurnReached=true end
  elseif state.manualTurnReached and turnKey~=state.manualTurnKey then
    state.requested,state.manualTurnKey,state.manualTurnReached=nil,nil,nil
  elseif state.requested and state.requestAge>8 and not state.change then
    state.requested=nil
  end

  local egoLength=world.egoLength or 4.9
  local targetSpeed=previewSpeed(plan,limit)
  if terminal and (not navigating or road.routeLimited) then
    local remaining=math.max(0,plan[#plan][3]-(navigating and 6 or 3))
    targetSpeed=math.min(targetSpeed,math.sqrt(3.4*remaining))
  end
  local lead=trackedLead(plan,world.traffic,egoLength,math.min(worldAge,.18))
  local turnClose=turn~=0 and turnDistance<clamp(14+speed*2.1,19,65)
  local direction,passMove
  if not navigating and state.requested and state.requestAge>.32 and not state.manualTurnKey then
    direction=state.requested
  elseif turnClose and turnDistance>math.max(17,speed*1.4) and maxLane>0 then
    local ideal=turn==1 and 0 or maxLane
    if state.lane~=ideal then direction=turn end
  elseif not state.requested and not turnClose and not road.routeActive and state.passOrigin~=nil
      and state.passOrigin~=state.lane then
    direction=state.passOrigin<state.lane and 1 or -1
    passMove="return"
  elseif not state.requested and not turnClose and speed>17 and lead and lead.gap<speed*1.9
      and limit-lead.speed>3.8 and not road.routeActive then
    direction=world.leftTraffic and -1 or 1
    passMove="pass"
  end

  if not memory and not state.change and direction and state.cooldown==0 and speed>3 and plan[#plan][3]>24 then
    local targetLane=state.lane-direction
    if targetLane>=0 and targetLane<=maxLane then
      local target=lanePlan(road,p,forward,targetLane,true)
      if laneClear(target,world.traffic,px,py,speed,worldAge,egoLength) then
        state.change={lane=targetLane,sign=direction,wait=0,travel=0,span=clamp(speed*2.6,18,60),
          manual=state.requested~=nil,passMove=passMove,fromLane=state.lane}
        state.requested=nil
      end
    end
  end

  local change=state.change
  if change then
    local target=change.lane<=maxLane and lanePlan(road,p,forward,change.lane,true)
    local clear=laneClear(target,world.traffic,px,py,speed,worldAge,egoLength)
    if not target or (not clear and change.travel<change.span*.33) then
      state.change=nil
      state.cooldown=2.5
    else
      change.wait=change.wait+dt
      if change.wait>.62 then
        change.travel=change.travel+speed*dt
        plan=blendedPlan(plan,target,change)
        local mergingLead=trackedLead(plan,world.traffic,egoLength,math.min(worldAge,.18))
        if mergingLead and (not lead or mergingLead.gap<lead.gap) then lead=mergingLead end
        if not clear then targetSpeed=math.min(targetSpeed,speed*.88) end
        if change.travel>=change.span then
          state.lane,state.change,state.cooldown=change.lane,nil,5
          if change.passMove=="pass" then state.passOrigin=change.fromLane
          else state.passOrigin=nil end
          if change.manual and rawSignal(e)==change.sign then state.autoSignal=change.sign end
        end
      end
    end
  end
  if not memory and not state.change then state.guide=plan end
  if memory then targetSpeed=math.min(targetSpeed,speed) end
  assistSignal(state,state.change and state.change.sign or turnClose and turn or 0)
  if turnClose then
    targetSpeed=math.min(targetSpeed,math.sqrt(6.4^2+3.8*math.max(0,turnDistance-8)))
    if crossingTraffic(plan,world.traffic,turnDistance,speed) then
      targetSpeed=math.min(targetSpeed,math.sqrt(3.3*math.max(0,turnDistance-5.5)))
    end
  end

  if road.routeActive and nav and nav.destination and nav.distance and nav.distance<85 then
    state.arrival=nav.destination
  elseif nav and nav.distance and nav.distance>=85 then state.arrival=nil end
  if state.arrival then
    local distance=math.sqrt((state.arrival[1]-px)^2+(state.arrival[2]-py)^2)
    if distance<65 then
      targetSpeed=math.min(targetSpeed,math.sqrt(3.1*math.max(0,distance-4)))
      if distance<6 and speed<.4 then targetSpeed=0 end
    end
  end
  local unrestrictedSpeed=targetSpeed
  if lead then
    local gap=5+speed*1.65
    local closingAllowance=clamp((lead.gap-gap)*.36,-16,15)
    targetSpeed=math.min(targetSpeed,math.max(0,lead.speed+closingAllowance))
    targetSpeed=math.min(targetSpeed,math.sqrt(lead.speed^2+4*math.max(0,lead.gap-4.4)))
  end

  local x,y=pointAlong(plan,clamp(4.8+speed*.51,4.8,30))
  local rx,ry=forward.y,-forward.x
  local dx,dy=x-px,y-py
  local square=math.max(dx*dx+dy*dy,2)
  local curvatureLimit=math.min(.14,3.05/math.max(18,speed*speed))
  local curvature=clamp(2*(dx*rx+dy*ry)/square,-curvatureLimit,curvatureLimit)
  local maxSteer=clamp(.58-speed*.016,.068,.56)
  local desiredSteer=clamp(math.atan(2.95*curvature)/.58,-maxSteer,maxSteer)
  if speed<.25 and targetSpeed<.45 then desiredSteer=0 end
  local steerStep=dt*clamp(.86-speed*.013,.28,.78)
  state.steer=state.steer+clamp(desiredSteer-state.steer,-steerStep,steerStep)
  local requested=clamp((targetSpeed-speed)*.66,-4,1.6)
  if terminal and plan[#plan][3]<math.max(9,4+speed*1.0) then requested=math.min(requested,0) end
  local emergency=lead and lead.gap<math.max(5,(speed-lead.speed)^2*.16) and speed>lead.speed+1.5
  if emergency then requested=-5.2 end
  state.acceleration=state.acceleration+clamp(requested-state.acceleration,-dt*(emergency and 9 or 3.2),dt*1.8)
  local throttle=clamp(state.acceleration*.30,0,.52)
  local brake=clamp(-state.acceleration*.134,0,.72)
  if targetSpeed<.25 and speed<.5 then brake,throttle=math.max(brake,.22),0 end
  input.event("steering",state.steer,"FILTER_AI",nil,nil,nil,source)
  input.event("throttle",throttle,"FILTER_AI",nil,nil,nil,source)
  input.event("brake",brake,"FILTER_AI",nil,nil,nil,source)

  local distance=math.min(clamp(105+speed*2.7,105,185),plan[#plan][3])
  local points={{px,py}}
  for _, point in ipairs(plan) do
    if point[3]>=distance then break end
    points[#points+1]={point[1],point[2]}
  end
  points[#points+1]={pointAlong(plan,distance)}
  local prediction={}
  if lead and lead.speed>1 then
    local endDistance=math.min(plan[#plan][3],lead.distance+clamp(lead.speed*1.35,7,27))
    prediction[1]={pointAlong(plan,lead.distance)}
    for _, point in ipairs(plan) do
      if point[3]>=endDistance then break end
      if point[3]>lead.distance then prediction[#prediction+1]={point[1],point[2]} end
    end
    prediction[#prediction+1]={pointAlong(plan,endDistance)}
  end
  state.display={path=points,leadId=lead and lead.id or nil,prediction=prediction}
  state.followingLead=lead~=nil and targetSpeed<unrestrictedSpeed-.5 and not state.arrived
end


local function newTrip() return {distance=0,time=0,energy=0} end
local trips={reset=newTrip(),start=newTrip(),charge=newTrip()}
local tripPage=0
local navigationPage=5
local clusterRouteDestination
local tripLoaded,tripRequested=false,false
local tripTimer,tripMenuHold,tripResetHeld=0,nil,false
local lastEnergy,lastCapacity,lastReady,charging

local function loadTrips(data)
  if tripLoaded then return end
  for _, key in ipairs({"reset","charge"}) do
    local saved=data[key]
    if type(saved)=="table" then
      trips[key]={distance=math.max(0,tonumber(saved.distance) or 0),
        time=math.max(0,tonumber(saved.time) or 0),energy=tonumber(saved.energy) or 0}
    end
  end
  lastEnergy=tonumber(data.storedEnergy)
  lastCapacity=tonumber(data.capacity)
  tripLoaded=true
end

local function storeTrips()
  if not tripLoaded then return end
  local data={reset=trips.reset,charge=trips.charge,storedEnergy=lastEnergy,capacity=lastCapacity}
  obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.saveTrips(%d,%s)",obj:getID(),serialize(data)))
end

local function clusterMenu(pressed)
  if pressed then
    if (electrics.values.ignitionLevel or 0)<1 then return end
    tripMenuHold,tripResetHeld=0,false
  elseif tripMenuHold then
    tripMenuHold=nil
    if tripResetHeld then return end
    tripPage=(tripPage+1)%7
  end
end

local function setDestination(x,y,drive,request,z)
  if page~="map" or (electrics.values.ignitionLevel or 0)<1 then return end
  mapDriveRequest=nil
  if mapDriveActive then stopAssist() end
  if x==nil then
    assistance.followingDestination,assistance.arrival,assistance.arrived=nil,nil,nil
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.navigate(%d,nil,nil,true)",obj:getID()))
  elseif type(x)=="number" and type(y)=="number" and x==x and y==y and math.abs(x)<100000 and math.abs(y)<100000 then
    assistance.arrival,assistance.arrived=nil,nil
    local e=electrics.values
    if drive==true and type(request)=="number" and request>=0 and request<1e9 and request==math.floor(request) then
      local gear=tostring(e.gear or ""):sub(1,1):upper()
      recordManualInput()
      if gear=="D" and (e.ignitionLevel or 0)>=2 and (e.parkingbrake or 0)<=.1 and driverInput("brake")<=.06 then
        mapDriveRequest=request
      end
    end
    if type(request)~="number" or request~=math.floor(request) or request<0 or request>=1e9 then request=nil end
    local altitude=type(z)=="number" and z==z and math.abs(z)<10000 and string.format("%.3f",z) or "nil"
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.navigate(%d,%.3f,%.3f,false,%s,%s,%s)",
      obj:getID(),x,y,request and tostring(request) or "nil",tostring(drive==true),altitude))
  end
end

local function updateTelemetry(dt,speed,ready)
  if not tripRequested then
    tripRequested=true
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.requestTrips(%d)",obj:getID()))
  end
  if ready and not lastReady then trips.start=newTrip() end
  if lastReady and not ready then storeTrips() end
  lastReady=ready
  local battery=energyStorage and energyStorage.getStorage("mainBattery")
  if battery then
    local now,capacity=battery.storedEnergy,battery.energyCapacity
    if lastEnergy and lastCapacity==capacity then
      local gain=now-lastEnergy
      if speed<.5 and gain>0 then
        charging=(charging or 0)+gain
        if charging>720000 then trips.charge=newTrip() charging=0 storeTrips() end
      elseif speed>1 then charging=0 end
      if ready and math.abs(gain)<540000 then
        for _, counter in pairs(trips) do counter.energy=counter.energy-gain end
      end
    end
    lastEnergy,lastCapacity=now,capacity
  end
  if ready then
    for _, counter in pairs(trips) do
      counter.distance=counter.distance+speed*dt
      counter.time=counter.time+dt
    end
    tripTimer=tripTimer+dt
    if tripTimer>=18 then tripTimer=0 storeTrips() end
  end
  if tripMenuHold then
    tripMenuHold=tripMenuHold+dt
    if tripPage==1 and tripMenuHold>=.82 and not tripResetHeld then
      trips.reset=newTrip()
      tripResetHeld=true
      storeTrips()
    end
  end
end

local function clusterInfo()
  local view={page=tripPage}
  if tripPage>=1 and tripPage<=3 then
    local source=trips[({"reset","start","charge"})[tripPage]]
    view.distance=source.distance/1000
    view.time=source.time
    if source.distance>150 then view.consumption=source.energy/36/source.distance end
    if source.time>1 then view.average=source.distance/source.time*3.6 end
  elseif tripPage==4 then
    view.pressures={}
    for _, wheel in pairs(wheels and wheels.wheels or {}) do
      local group=wheel.pressureGroupId
      if group and wheel.name then
        view.pressures[wheel.name]=math.max(0,(obj:getGroupPressure(group)-101325)/100000)
      end
    end
  elseif tripPage==navigationPage then
    view.navigation=world.navigation
  elseif tripPage==6 then
    local front=powertrain and powertrain.getDevice("frontMotor")
    local rear=powertrain and powertrain.getDevice("rearMotor")
    local function motorPower(motor)
      return motor and (motor.outputTorque1 or 0)*(motor.outputAV1 or 0)/1000 or 0
    end
    view.front,view.rear=motorPower(front),motorPower(rear)
    view.awd=front~=nil and rear~=nil
  end
  return view
end

local function sendControls()
  htmlTexture.call(main, "cockpit.controls", {
    page = page, quick = quick, appsOpen = appsOpen, theme = theme, brightness = brightness,
    volume = volume, track = track, playing = playing, pressedTile = pressedTile, favorites = favorites,
    ambientOpen=ambientOpen,ambientPreset=ambientPreset
  })
end

local function parkInputs(steer, gas, brake)
  input.event("steering",steer,"FILTER_AI",nil,nil,nil,source)
  input.event("throttle",gas,"FILTER_AI",nil,nil,nil,source)
  input.event("brake",brake,"FILTER_AI",nil,nil,nil,source)
end

local function releaseParkingInputs()
  if not input or not input.state then return end
  for _, axis in ipairs(axes) do
    if input.state[axis] and input.state[axis].source == source then
      local state = manual[axis] or {0,FILTER_DIRECT,nil,nil,nil,"local"}
      input.event(axis,state[1],state[2],state[3],state[4],state[5],state[6])
    end
  end
end

local function cancelSelfPark()
  if not selfPark then return end
  if selfPark.status == "active" or selfPark.status == "stopping" then
    selfPark.status,selfPark.result = "stopping","cancelled"
  else
    releaseParkingInputs()
    selfPark=nil
  end
end

local function searchParking(preferred)
  parkTicket=parkTicket+1
  local pos, heading=obj:getPosition(),obj:getDirectionVector()
  selfPark={status="searching",time=0,position=pos,heading=heading,plan=preferred}
  obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.requestParkingPlan(%d,%d,%s)",
    obj:getID(),parkTicket,preferred and string.format("%q",preferred.key) or "nil"))
end

local function requestSelfPark()
  if selfPark and (selfPark.status=="searching" or selfPark.status=="selected"
    or selfPark.status=="active" or selfPark.status=="stopping") then
    cancelSelfPark()
    return
  end
  local e=electrics.values
  if (e.ignitionLevel or 0)<2 or math.abs(e.airspeed or e.wheelspeed or 0)>2.5 then return end
  stopAssist()
  searchParking()
end

local function resetParkingLeg(state)
  state.index,state.shiftWait,state.check,state.checkAge=1,0,0,0
  state.steer,state.stuck=0,0
  state.clear,state.engaged,state.changingLeg=nil,nil,nil
end

local function acceptParkingPlan(ticket, plan)
  if ticket~=parkTicket or not selfPark or selfPark.status~="searching" then return end
  if not plan then selfPark=nil return end
  if not plan.path or #plan.path<2 then
    selfPark.status,selfPark.plan="selected",plan
    return
  end
  selfPark={status="active",plan=plan,time=0,leg=1}
  resetParkingLeg(selfPark)
end

local function setParkingClearance(ticket, clear, leg)
  if ticket==parkTicket and selfPark and selfPark.status=="active"
    and not selfPark.changingLeg and selfPark.leg==(leg or 1) then
    selfPark.clear,selfPark.checkAge=clear==true,0
  end
end

local function updateSelfPark(dt, speed, pos, direction, gear, on)
  local state = selfPark
  if not state then return end
  state.time = state.time + dt
  if not on then releaseParkingInputs() selfPark=nil return end
  if state.status=="searching" then
    if state.time>2 or speed>2.5 then selfPark=nil end
    return
  end
  if state.status=="selected" then
    if speed>2.5 or state.time>35 then
      selfPark=nil
    elseif (pos-state.position):length()>1.2 or direction:dot(state.heading)<.975 then
      searchParking(state.plan)
    end
    return
  end
  if state.status ~= "active" and state.status ~= "stopping" then
    state.noticeTime = (state.noticeTime or 4)-dt
    if state.noticeTime<=0 then selfPark=nil end
    return
  end
  recordManualInput()
  if state.time > .55 and (driverInput("brake") > .13 or driverInput("throttle") > .14 or math.abs(driverInput("steering")) > .27) then
    releaseParkingInputs()
    state.status = "cancelled"
    return
  end
  local shift = controller.mainController and controller.mainController.shiftToGearIndex
  if not shift then releaseParkingInputs() selfPark=nil return end
  if state.status == "stopping" then
    parkInputs(0,0,.72)
    if speed < .12 then
      shift(1)
      releaseParkingInputs()
      state.status = state.result
    end
    return
  end
  local function stop(result)
    parkInputs(0,0,.72)
    state.status,state.result="stopping",result
  end
  if state.changingLeg then
    parkInputs(0,0,.65)
    if speed<.12 then
      state.leg=state.leg+1
      resetParkingLeg(state)
    end
    return
  end
  local plan=state.plan.legs and state.plan.legs[state.leg] or state.plan
  local function finishLeg()
    if state.plan.legs and state.leg<#state.plan.legs then
      parkInputs(0,0,.65)
      state.changingLeg=true
    else
      stop("complete")
    end
  end
  state.check,state.checkAge=state.check-dt,state.checkAge+dt
  if state.check <= 0 then
    state.check=.16
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.checkParkingMotion(%d,%d,%d,%d)",obj:getID(),parkTicket,plan.sign,state.leg))
  end
  if state.clear == false or state.time>45 or speed>3.1 or (electrics.values.parkingbrake or 0)>.25 then
    stop("blocked") return
  end
  if state.clear ~= true then
    parkInputs(0,0,.65)
    if state.checkAge>.8 then stop("blocked") end
    return
  elseif state.checkAge>.65 then
    stop("blocked") return
  end
  local targetGear = plan.sign > 0 and "D" or "R"
  if gear ~= targetGear then
    if state.engaged then
      releaseParkingInputs()
      state.status="cancelled"
      return
    end
    parkInputs(0,0,.65)
    if speed<.15 and state.time>=state.shiftWait then
      shift(plan.sign>0 and 2 or -1)
      state.shiftWait=state.time+.5
    end
    return
  end

  state.engaged=true
  local f=vec3(direction.x,direction.y,0):normalized()
  local axle=vec3(pos.x,pos.y,0)-f*2.04
  local points=plan.path
  local nearest, best = state.index, math.huge
  for i=math.max(1,state.index-1),math.min(#points,state.index+7) do
    local point=points[i]
    local squared=(axle.x-point[1])^2+(axle.y-point[2])^2
    if squared<best then nearest,best=i,squared end
  end
  if best>2.25 then stop("blocked") return end
  state.index=nearest
  local last=points[#points]
  local remaining=(vec3(last[1],last[2],0)-axle):length()
  if remaining<.32 and nearest>=#points-2 then finishLeg() return end
  local lookAhead=1.30+speed*.35
  local x,y=pointAlong(points,points[nearest][3]+lookAhead)
  local dx,dy=x-axle.x,y-axle.y
  if nearest>=#points-2 and dx*f.x*plan.sign+dy*f.y*plan.sign<-.16 then
    if remaining<.70 then finishLeg() else stop("blocked") end
    return
  end
  local curvature=clamp(2*(dx*f.y-dy*f.x)/math.max(dx*dx+dy*dy,.48),-.196,.196)
  local steer=clamp(math.atan(2.95*curvature)/.58,-.93,.93)
  state.steer=state.steer+clamp(steer-state.steer,-dt*2.4,dt*2.4)
  local desired=math.min(1.30,math.sqrt(math.max(.04,(remaining-.16)*1.5)))
  local throttle=speed<desired-.06 and clamp((desired-speed)*.11+.06,0,.19) or 0
  local brake=clamp((speed-desired)*.60,0,.72)
  state.stuck=throttle>.08 and speed<.07 and state.stuck+dt or 0
  if state.stuck>4 then stop("blocked") return end
  parkInputs(state.steer,throttle,brake)
end

local function cacheMounts()
  local byName = {}
  for cid, node in pairs(v.data.nodes or {}) do
    local name = node.name or node.id
    if type(name) == "string" and type(cid) == "number" and node.pos then
      byName[name] = {cid = node.cid or cid, pos = node.pos}
    end
  end
  local beamByNodes = {}
  for cid, beam in pairs(v.data.beams or {}) do
    local a, b = beam.id1, beam.id2
    if type(a) == "number" and type(b) == "number" then
      local id = math.min(a,b)..":"..math.max(a,b)
      beamByNodes[id] = beamByNodes[id] or {}
      table.insert(beamByNodes[id],beam.cid or cid)
    end
  end
  cameraMounts = {}
  for side, pairsOfNodes in pairs(mountPairs) do
    local mounts = {}
    for _, names in ipairs(pairsOfNodes) do
      local a, b = byName[names[1]], byName[names[2]]
      if a and b then
        local key = math.min(a.cid,b.cid)..":"..math.max(a.cid,b.cid)
        mounts[#mounts+1] = {a.cid,b.cid,(vec3(a.pos)-vec3(b.pos)):length(),beamByNodes[key]}
      end
    end
    cameraMounts[side] = mounts
  end
end

local function damagedCamera(side)
  local mounts = cameraMounts[side]
  if not mounts or #mounts == 0 then return true end
  if side == "front" and beamstate then
    local broken = beamstate.brokenBreakGroups or {}
    local deform = (beamstate.deformGroupDamage or {}).frontflashers_break
    if broken.frontbumper_M or (deform and (deform.damage or 0) >= .12) then return true end
  end
  for _, pair in ipairs(mounts) do
    for _, cid in ipairs(pair[4] or {}) do
      if obj:beamIsBroken(cid) then return true end
    end
    local length = (vec3(obj:getNodePosition(pair[1])) - vec3(obj:getNodePosition(pair[2]))):length()
    if math.abs(length - pair[3]) > math.max(.036, pair[3] * .17) then return true end
  end
  return false
end

local function requestParking(active, selected)
  obj:queueGameEngineLua(string.format(
    "extensions.audie5Parking.setRequest(%d,%s,%q)", obj:getID(), tostring(active), selected or ""))
end

local driveModeNames={comfort="Comfort",sport="Sport",off="ESC & TC Off"}

local function updateDriverAlerts(dt, battery)
  local state=driverAlerts
  state.arrivalNotice=math.max(0,(state.arrivalNotice or 0)-dt)
  for _,side in ipairs({"front","rear"}) do
    local blocked=worldAge<.8 and world.cameraObstruction and world.cameraObstruction[side]
    state.blocked[side]=blocked and math.min(1,state.blocked[side]+dt) or 0
  end
  local following=assistance.active and assistance.followingLead
  state.followTime=following and clamp(state.followTime+dt,0,1.2) or math.max(0,state.followTime-dt)
  if state.followTime>=.75 then state.following=true
  elseif state.followTime==0 then state.following=false end

  state.sample=state.sample-dt
  if state.sample<=0 then
    state.sample=.25
    if not cameraMounts then cacheMounts() end
    for _,side in ipairs({"front","rear"}) do
      cameraFaults[side]=cameraFaults[side] or damagedCamera(side)
    end
    for _,wheel in pairs(wheels and wheels.wheels or {}) do
      if wheel.pressureGroupId and wheel.name and (wheel.startingPressure or 0)>101325 then
        local expected=wheel.startingPressure-101325
        local actual=obj:getGroupPressure(wheel.pressureGroupId)-101325
        state.lowTires[wheel.name]=actual<expected*(state.lowTires[wheel.name] and .80 or .75)
      end
    end
    local modes=controller.getController("driveModes")
    local mode=modes and modes.getCurrentDriveModeKey and modes.getCurrentDriveModeKey()
    state.mode=driveModeNames[mode]
    state.motorFault=damageTracker and (damageTracker.getDamage("powertrain","frontMotor")
      or damageTracker.getDamage("powertrain","rearMotor"))
  end
  if type(battery)=="number" then
    state.lowBattery=battery<=(state.lowBattery and .17 or .15)
  end
end

local function collectDriverAlerts(e, gear, battery)
  local state=driverAlerts
  local lowBattery=state.lowBattery and type(battery)=="number"
  local warnings={}
  local function warn(text,detail,critical)
    warnings[#warnings+1]={text=text,detail=detail,critical=critical or false}
  end
  if state.crash then warn("Crash detected","Pull over safely",true) end
  if lowBattery and battery<=.05 then warn("Battery critical",string.format("%.0f%% remaining",battery*100),true) end
  if state.motorFault then warn("Drive system fault","Check the vehicle") end
  local low={}
  for name,isLow in pairs(state.lowTires) do
    if isLow then low[#low+1]=name end
  end
  if #low>0 then
    table.sort(low)
    warn("Low tire pressure",table.concat(low,", "))
  end
  for _,side in ipairs({"front","rear"}) do
    local label=side=="front" and "Front camera" or "Rear camera"
    if cameraFaults[side] then warn(label.." damaged")
    elseif state.blocked[side]>=.65 then warn(label.." covered") end
  end
  if lowBattery and battery>.05 then warn("Low battery",string.format("%.0f%% remaining",battery*100)) end
  if (gear=="R" or gear=="D") and ((e.door_FL_coupler_notAttached or 0)>0 or (e.door_FR_coupler_notAttached or 0)>0
      or (e.door_RL_coupler_notAttached or 0)>0 or (e.door_RR_coupler_notAttached or 0)>0) then
    warn("Door open","Check doors before driving")
  end
  return {warnings=warnings,selfDrive=assistance.active,following=assistance.active and state.following,
    arrived=(state.arrivalNotice or 0)>0,mode=state.mode}
end

local function updateParking(dt, enabled, reverse, speed)
  if reverse and not reverseWas then
    parkingView, quick, appsOpen, parkingOpen, parkingTimer = "rear", false, false, false, 0
    sendControls()
  elseif reverseWas and not reverse then
    parkingView, quick, appsOpen = "rear", false, false
    sendControls()
  end
  reverseWas = reverse
  if speed > 25 or not enabled then parkingOpen = false end
  local active = enabled and (reverse or parkingOpen)
  parkingTimer = parkingTimer - dt
  if active and parkingTimer <= 0 then
    parkingTimer = .12
    if not cameraMounts then cacheMounts() end
    for side in pairs(mountPairs) do cameraFaults[side] = cameraFaults[side] or damagedCamera(side) end
    if cameraFaults[parkingView] then
      parkingView = "orbit"
      for _, side in ipairs(reverse and {"rear","front","left","right"} or {"front","rear","left","right"}) do
        if not cameraFaults[side] then parkingView = side break end
      end
    end
    requestParking(true, parkingView)
    parkingRequested = true
  elseif not active and parkingRequested then
    parkingRequested, parkingTimer = false, 0
    requestParking(false)
  end
  return active
end

local function sendAmbient()
  htmlTexture.call(ambientDash,"e5Ambient",ambientPreset,false)
  htmlTexture.call(ambientTrim,"e5Ambient",ambientPreset,true)
end

local function reset()
  if selfPark then releaseParkingInputs() end
  selfPark=nil
  stopAssist()
  if parkingRequested then requestParking(false) end
  parkingRequested = false
  parkingView, parkingOpen, reverseWas, parkingTimer = "rear", false, false, 0
  cameraFaults = {}
  driverAlerts={crash=false,sample=0,blocked={front=0,rear=0},lowTires={},followTime=0}
  tripPage,tripMenuHold,lastReady=0,nil,false
  clusterRouteDestination=nil
  trips.start=newTrip()
  manual={}
  worldAge,roadAge=math.huge,math.huge
  wheelTimer,lastWheelAngle=0,nil
  page, quick, theme, brightness, volume, track, playing, appsOpen = "home", false, "auto", 3, 2, 1, false, false
  ambientOpen,ambientReturn=false,false
  ambientPreset=ambientPreset or ambientDefault
  lastAmbientPreset=lastAmbientPreset or ambientDefault
  updateTimer, worldTimer, mapTimer, mapRequests = 0, 0, 0, 0
  roofSamples, dark, world, maneuvering = 0, false, {}, false
  pressedTile = nil
  roadDirty = true
  mapDriveRequest=nil
  lastHudOn, lastAvatarOn = nil, nil
  avatarGlowHold = 0
  cameraMounts = nil
end

local function init()
  reset()
  htmlTexture.create(main, root .. "main.html", 1728, 326, 30, "automatic")
  htmlTexture.create(cluster, root .. "cluster.html", 704, 264, 30, "automatic")
  htmlTexture.create(avatar, root .. "avatar.html", 224, 220, 30, "automatic")
  htmlTexture.create(ambientDash,root.."ambient-strip.html",16,16,5,"automatic")
  htmlTexture.create(ambientTrim,root.."ambient-strip.html",16,16,5,"automatic")
  hasHud = false
  for _, flexbody in pairs(v.data.flexbodies or {}) do
    if flexbody.mesh == "audie5_windshield_hud" then
      hasHud = true
      break
    end
  end
  if hasHud then htmlTexture.create(hud, root .. "hud.html", 420, 154, 30, "automatic") end
  obj:queueGameEngineLua("extensions.load('audie5CockpitGE'); extensions.load('audie5CockpitTouch'); extensions.load('audie5Parking'); extensions.audie5CockpitTouch.syncAvatar()")
end

local function setWorld(data)
  local guidance=data.navigation
  local destination=guidance and guidance.destination
  if destination then
    local previous=clusterRouteDestination
    if not previous or (destination[1]-previous[1])^2+(destination[2]-previous[2])^2>1 then
      tripPage,tripMenuHold=navigationPage,nil
      clusterRouteDestination=destination
    end
  elseif not (guidance and guidance.pending) then
    clusterRouteDestination=nil
  end

  if data.covered then
    roofSamples = math.min(roofSamples + 1, 3)
  else
    roofSamples = math.max(roofSamples - 1, 0)
  end
  dark = data.night or roofSamples >= (dark and 1 or 2)
  local road = data.road
  if road and road.mainIndex then
    roadAge=0
    if not road.revision or not world.road or world.road.revision~=road.revision then roadDirty=true end
  elseif road and road.routePending then
    roadAge=0
    roadDirty=true
  elseif roadAge<2.7 and not data.clearRoad then
    data.road=world.road
  else
    roadDirty=true
  end
  world=data
  worldAge=0
end

local function press(action)
  if (electrics.values.ignitionLevel or 0) < 1 then return end
  local swatch=action:match("^ambient_(%d+)$")
  if swatch then
    local preset=tonumber(swatch)
    if ambientOpen and not reverseWas and preset>=0 and preset<=ambientCount then
      ambientPreset=(preset==0 and ambientPreset==0) and lastAmbientPreset or preset
      if ambientPreset>0 then lastAmbientPreset=ambientPreset end
      sendAmbient()
      sendControls()
    end
    return
  elseif action=="ambient_settings" then
    ambientReturn,ambientOpen,appsOpen,quick=appsOpen,true,false,false
  elseif action=="close_ambient" then
    appsOpen,ambientOpen=ambientReturn,false
  elseif action == "self_park" then
    requestSelfPark()
  elseif action == "stop_self_park" then
    cancelSelfPark()
  elseif action == "launch_climate" or action == "launch_sound" or action == "launch_seat" then
    local tile = {launch_climate="panel_fan", launch_sound="volume", launch_seat="panel_seat"}
    quick, appsOpen, pressedTile = true, false, tile[action]
  elseif action == "favorite" then
    favorites[track] = not favorites[track]
  elseif action == "nav_clear" then
    setDestination(nil,nil)
  elseif action == "panel_cameras" then
    if math.abs(electrics.values.wheelspeed or 0) * 3.6 <= 25 and not reverseWas then
      parkingOpen, parkingView, parkingTimer = not parkingOpen, "rear", 0
    end
    quick, appsOpen = false, false
  elseif action == "close_camera" then
    parkingOpen = false
  elseif action:sub(1,4) == "cam_" then
    local view = action:sub(5)
    if (reverseWas or parkingOpen) and parkingViews[view] and not cameraFaults[view] then
      parkingView, parkingTimer = view, 0
    end
  elseif action == "swipe_next" or action == "swipe_previous" then
    if not quick and not appsOpen and not ambientOpen and not reverseWas and not parkingOpen then
      for index, value in ipairs(pageOrder) do
        if value == page then
          local step = action == "swipe_next" and 1 or -1
          page = pageOrder[clamp(index + step, 1, #pageOrder)]
          break
        end
      end
    end
  elseif action == "app_drawer" then
    appsOpen,quick,ambientOpen=not appsOpen,false,false
  elseif action == "close_apps" then
    appsOpen=false
  elseif action == "quick" then
    quick,appsOpen,ambientOpen=not quick,false,false
    pressedTile = nil
  elseif action == "home" or action == "apps" or action == "map" or action == "media" or action == "browser" or action == "youtube" or action == "bilibili" or action == "music" or action == "tunein" then
    page,quick,appsOpen,parkingOpen,ambientOpen=action,false,false,false,false
  elseif action == "lights" or action == "hazards" then
    if action == "lights" then electrics.toggle_lights() else electrics.toggle_warn_signal() end
    if quick then pressedTile = action end
  elseif action:match("^preset_[123]$") then
    track, playing = tonumber(action:sub(-1)), true
  elseif quick then
    pressedTile = action
    if action == "theme" then
      theme = ({auto = "dark", dark = "light", light = "auto"})[theme]
    elseif action == "brightness" then
      brightness = brightness % 3 + 1
    elseif action == "volume" then
      volume = (volume + 1) % 4
    end
  elseif action == "play" then
    playing = not playing
  elseif action == "next" or action == "previous" then
    track = (track - 1 + (action == "next" and 1 or -1)) % 3 + 1
  end
  sendControls()
end

local function setSlider(action, value)
  if not quick or (electrics.values.ignitionLevel or 0) < 1 or type(value) ~= "number" then return end
  local amount = math.floor(clamp(value,0,1)*3+.5)
  if action == "brightness" then
    brightness = math.max(1,amount)
  elseif action == "volume" then
    volume = amount
  end
  pressedTile = action
  sendControls()
end

local function updateGFX(dt)
  local e = electrics.values
  local on = (e.ignitionLevel or 0) > 0
  e.audie5Ambient = on and ambientPreset>0 and 1 or 0
  e.audie5AmbientPools = on and ambientPreset==ambientDefault and 1 or 0
  local avatarOn = on and playerInfo.anyPlayerSeated and avatarVisible == true
  if lastAvatarOn ~= avatarOn then
    if lastAvatarOn then avatarGlowHold = avatarFadeHold end
    htmlTexture.call(avatar, "e5Avatar", avatarOn == true)
    lastAvatarOn = avatarOn
  else
    avatarGlowHold = math.max(0, avatarGlowHold - dt)
  end
  e.audie5Avatar = (avatarOn or avatarGlowHold > 0) and 1 or 0
  local motion = math.max(math.abs(e.wheelspeed or 0), math.abs(e.airspeed or 0))
  local doorsOpen = (e.door_FL_coupler_notAttached or 0) > 0 or (e.door_FR_coupler_notAttached or 0) > 0
    or (e.door_RL_coupler_notAttached or 0) > 0 or (e.door_RR_coupler_notAttached or 0) > 0
  local inPark = tostring(e.gear or ""):sub(1,1):upper() == "P"
  e.audie5Puddle = inPark and not doorsOpen and motion < .42 and 1 or 0
  if not playerInfo.anyPlayerSeated then
    stopAssist()
    if selfPark then releaseParkingInputs() selfPark=nil end
    updateParking(dt, false, false, 0)
    if hasHud and lastHudOn ~= false then htmlTexture.call(hud, "e5Hud.update", {on=false}) lastHudOn=false end
    return
  end
  worldAge=worldAge+dt
  roadAge=roadAge+dt
  if roadAge>2.7 and world.road and world.road.mainIndex then world.road={} roadDirty=true end
  local speed = math.abs(e.airspeed or e.wheelspeed or 0) * 3.6
  local gear = tostring(e.gear or ""):sub(1,1):upper()
  local reverse = gear=="R" or (not gear:find("^[NPDMSBL]$") and ((e.reverse or 0)>0 or (e.gearIndex or 0)<0))
  if gear=="" then gear=reverse and "R" or "P" end
  local parked = gear == "P"
  local parking = updateParking(dt, on, reverse and on, speed)
  maneuvering = parked or reverse or speed <= (maneuvering and 20 or 16)
  local p = obj:getPosition()
  local dir = obj:getDirectionVector()
  local ready=(e.ignitionLevel or 0)>=2
  updateTelemetry(dt,speed/3.6,ready)
  if mapDriveRequest and (page~="map" or gear~="D" or not ready or parking or appsOpen or quick or ambientOpen or
      (e.parkingbrake or 0)>.1 or driverInput("brake")>.06) then mapDriveRequest=nil end
  updateSelfPark(dt,speed/3.6,p,dir,gear,ready)
  assistance.followingLead=false
  if not selfPark then updateAssist(dt,p,dir,speed/3.6,gear,e) end
  local battery=e.electricsEnergyStorage or e.fuel
  if (e.postCrashBrakeTriggered or 0)>0 then driverAlerts.crash=true end
  if on then updateDriverAlerts(dt,battery) end
  e.audie5CockpitDay = on and not world.night and 1 or 0
  wheelTimer=wheelTimer-dt
  local wheelAngle=e.steering or 0
  if wheelTimer<=0 and (not lastWheelAngle or math.abs(wheelAngle-lastWheelAngle)>.35) then
    lastWheelAngle,wheelTimer=wheelAngle,.025
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.setWheelPose(%d, %.3f)",obj:getID(),wheelAngle))
  end
  worldTimer = worldTimer - dt
  if worldTimer <= 0 then
    worldTimer = assistance.active and 0.066 or maneuvering and 0.15 or 0.095
    obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.sample(%d, %s, %s, %s, %.3f, %s, %d, %s, %s)",
      obj:getID(),tostring(maneuvering),tostring(reverse),tostring(parked),e.steering or 0,
      tostring(assistance.active),assistance.requested or 0,tostring(page=="map"),tostring(on)))
  end

  mapTimer = mapTimer - dt
  if mapTimer <= 0 and mapRequests < 3 then
    mapRequests = mapRequests + 1
    htmlTexture.call(avatar, "e5Avatar", avatarOn == true)
    mapTimer = 4
    sendAmbient()
    obj:queueGameEngineLua(string.format("extensions.ui_uinavi.requestVehicleDashboardMap(%q, %q, %d)", main, "cockpit.setMap", obj:getID()))
    sendControls()
  end

  updateTimer = updateTimer - dt
  if updateTimer > 0 then return end
  updateTimer = 1/30 + math.max(-1/30,updateTimer)
  local maneuver
  if selfPark then
    local plan=selfPark.plan
    local leg=plan and plan.legs and plan.legs[selfPark.leg]
    maneuver={status=selfPark.status,key=plan and plan.key,path=plan and plan.path,target=plan and plan.target,
      index=selfPark.index and selfPark.index+(leg and leg.offset or 0)}
  end
  local data = {
    assist = assistance.active and assistance.display or nil,
    x = p.x, y = p.y, fx = dir.x, fy = dir.y, speed = speed, gear = gear, surroundings = maneuvering and not assistance.active and (speed<4 or roadAge>.5),
    parking = {active=parking, selected=parkingView, faults=cameraFaults,
      maneuver=maneuver and {status=maneuver.status}},
    reverse = reverse, on = on, ready = (e.ignitionLevel or 0) >= 2,
    battery = battery, brake = e.brake or 0,
    throttle = e.throttle or 0, parkingBrake = (e.parkingbrake or 0) > 0.5,
    headlamps = (e.lowhighbeam or 0) > 0, highbeam = (e.highbeam or 0) > 0,
    left = (e.signal_L or 0) > 0, right = (e.signal_R or 0) > 0, hazards = (e.hazard_enabled or 0) > 0,
    dark = dark, clock = world.clock, temperature = world.temperature,
    offlineAppDriver = world.offlineAppDriver,
    traffic = world.traffic, spaces = world.spaces, trafficAge = math.min(worldAge,.12),
    steering = e.steering_input or 0
  }
  data.navigation=world.navigation
  htmlTexture.call(main, "cockpit.update", data)
  if hasHud and (on or lastHudOn ~= false) then
    local road = world.road
    local edge = road and road.segments and road.segments[road.mainIndex or 0]
    local guidance = world.navigation
    htmlTexture.call(hud, "e5Hud.update", {on=on, speed=speed, gear=gear, dark=dark,
      limit=edge and edge[13] and edge[13]*3.6 or nil,
      navigation=guidance and guidance.points and guidance.turn or nil,
      distance=guidance and (guidance.turnDistance or guidance.distance), parking=selfPark and (selfPark.status=="active" or selfPark.status=="stopping"), assist=assistance.active})
    lastHudOn = on
  end
  data.navigation=nil
  data.parking=nil
  data.info=clusterInfo()
  data.alerts=on and collectDriverAlerts(e,reverse and "R" or gear,battery)
  data.parkAssist=maneuver and maneuver.status
  if maneuver and (maneuver.status=="searching" or maneuver.status=="selected"
    or maneuver.status=="active" or maneuver.status=="stopping") then
    data.parkPlan=maneuver
  end
  local clusterRoad=world.road or {}
  data.roadShiftX,data.roadShiftY=clusterRoad.shiftX,clusterRoad.shiftY
  if roadDirty then
    data.road=clusterRoad
    roadDirty=false
  end
  htmlTexture.call(cluster, "cluster.update", data)
end

M.loadTrips=loadTrips
M.clusterMenu=clusterMenu
M.cancelClusterMenu=function() tripMenuHold=nil end
M.setDestination=setDestination
M.mediaOpen = function(provider)
  if provider~="" and (provider~=page or (provider~="browser" and provider~="youtube" and provider~="bilibili" and provider~="music")
    or (electrics.values.ignitionLevel or 0)<1) then return end
  obj:queueGameEngineLua(string.format("extensions.load('audie5MediaRelay'); extensions.audie5MediaRelay.setOpen(%d,%q)",
    obj:getID(),provider))
end
M.mediaInput = function(kind,x,y,delta)
  if (page~="browser" and page~="youtube" and page~="bilibili" and page~="music") or (electrics.values.ignitionLevel or 0)<1 then return end
  if kind~="click" and kind~="scroll" and
    not (page=="browser" and (kind=="back" or kind=="home" or kind=="reload")) then return end
  if type(x)~="number" or type(y)~="number" or type(delta)~="number" or
    not (x>=0 and x<786 and y>=0 and y<326 and math.abs(delta)<=600) then return end
  obj:queueGameEngineLua(string.format("extensions.audie5MediaRelay.input(%d,%q,%.2f,%.2f,%.2f)",
    obj:getID(),kind,x,y,delta))
end
M.mediaNavigate = function(query,typing)
  if (page~="browser" and page~="youtube" and page~="bilibili") or (electrics.values.ignitionLevel or 0)<1 then return end
  if type(query)~="string" or #query>256 or not query:match("^[%g ]+$") then return end
  if typing==true and page~="browser" then return end
  obj:queueGameEngineLua(string.format("extensions.audie5MediaRelay.navigate(%d,%q,%s)",obj:getID(),query,tostring(typing==true)))
end
M.mediaKey = function(kind,text)
  if (page~="browser" and page~="youtube" and page~="bilibili") or (electrics.values.ignitionLevel or 0)<1 then return end
  if kind~="type" and kind~="enter" and kind~="backspace" then return end
  if type(text)~="string" or #text>16 or text:find("[%z\1-\31]") then return end
  obj:queueGameEngineLua(string.format("extensions.audie5MediaRelay.key(%d,%q,%q)",obj:getID(),kind,text))
end
M.requestSteamProfile = function(request)
  if (electrics.values.ignitionLevel or 0) < 1 or page ~= "media" then return end
  if type(request)~="number" or not (request>=1 and request<=2147483647) then return end
  obj:queueGameEngineLua(string.format("extensions.audie5CockpitGE.requestSteamProfile(%d,%d)",obj:getID(),request))
end
M.mapAssistReady=mapAssistReady
M.toggleAssist = toggleAssist
M.stopAssist = stopAssist
M.acceptParkingPlan = acceptParkingPlan
M.setParkingClearance = setParkingClearance
M.setAvatarVisible = function(visible) avatarVisible = visible == true end
M.init = init
M.reset = reset
M.press = press
M.setSlider = setSlider
M.setWorld = setWorld
M.updateGFX = updateGFX
return M

