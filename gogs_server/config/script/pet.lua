PetEvolve= 
{
     [15]=
     {
          [1] = {      
               [1]=17,
               [2]=5,
               [3]=462,

             },
          [2] = {      
               [1]=20,
               [2]=6,
               [3]=620,

             },
          [3] = {      
               [1]=24,
               [2]=8,
               [3]=663,
          },
     },
     [45]=
     {
          [1] = {      
               [1]=20,
               [2]=7,
               [3]=567,

             },
          [2] = {      
               [1]=29,
               [2]=9,
               [3]=934,

             },
          [3] = {      
               [1]=36,
               [2]=11,
               [3]=999,
          },
     },
     [70]=
     {
          [1] = {      
               [1]=30,
               [2]=9,
               [3]=837,

             },
          [2] = {      
               [1]=41,
               [2]=13,
               [3]=1290,

             },
          [3] = {      
               [1]=49,
               [2]=15,
               [3]=1380,
          },
     },
     [90]=
     {
          [1] = {      
               [1]=38,
               [2]=12,
               [3]=1047,

             },
          [2] = {      
               [1]=48,
               [2]=15,
               [3]=1512,

             },
          [3] = {      
               [1]=58,
               [2]=18,
               [3]=1618,
          },
     },
}

PetSkillBook={
   [15]={
       [1]=17822,
       [2]=17826,
       [3]=17830,
       [4]=17834,
       [5]=17840,
       [6]=17844,
   },
   [45]={
       [1]=17823,
       [2]=17827,
       [3]=17831,
       [4]=17835,
       [5]=17841,
       [6]=17845,
   },
   [70]={
       [1]=17824,
       [2]=17828,
       [3]=17832,
       [4]=17836,
       [5]=17838,
       [6]=17842,
       [7]=17846,
   },
   [90]={
       [1]=17825,
       [2]=17829,
       [3]=17833,
       [4]=17837,
       [5]=17839,
       [6]=17843,
       [7]=17847,
   },
}

SkillSumLel={
[1312]=1,
[116]=1,
[116]=1,
[99]=1,
[100]=1,
[101]=1,
[1232]=45,
[1234]=45,
[1235]=45,
[1264]=45,
[1257]=15,
[1259]=15,
[1262]=15,
[1263]=15,
[1270]=70,
[1272]=70,
[1273]=70,
[1275]=70,
[1279]=90,
[1281]=90,
[1282]=90,
[1283]=90,
[1308]=15,
[1309]=45,
[1310]=70,
[1311]=90,
[1312]=15,
[1313]=45,
[1530]=70,
[1531]=90,
[1532]=15,
[1533]=45,
[1534]=70,
[1535]=90,
[1536]=15,
[1537]=45,
[1538]=70,
[1539]=90,
[1540]=70,
[1541]=90,
[1542]=70,
[1543]=90,
[1544]=15,
[1545]=45,
[1546]=70,
[1547]=90,
[1548]=15,
[1549]=45,
[1550]=70,
[1551]=90,
[1552]=15,
[1553]=45,
[1554]=70,
[1555]=90,
[1556]=15,
[1557]=45,
[1558]=70,
[1559]=90,
[1560]=70,
[1561]=90,
[1562]=15,
[1563]=45,
[1564]=70,
[1565]=90,
[1566]=15,
[1567]=45,
[1568]=70,
[1569]=90,
[1570]=45,
[1571]=70,
[1572]=90,
[1573]=45,
[1574]=70,
[1575]=90,
[1576]=45,
[1577]=70,
[1578]=90,
[1233]=45,
[1258]=15,
[1260]=15,
[1261]=45,
[1265]=45,
[1271]=70,
[1274]=70,
[1276]=70,
[1277]=90,
[1278]=45,
[1280]=90,
[1285]=90,
[1286]=70,
[1287]=90,
[1580]=70,
[1581]=90,
}

PetSkillScore=
{
	[15]=
		{
			[1]=50,
			[2]=75,
			[3]=100,
		},
	[45]=
		{
			[1]=72,
			[2]=108,
			[3]=144,
		},
	[70]=
		{
			[1]=100,
			[2]=150,
			[3]=200,
		},
	[90]=
		{
			[1]=150,
			[2]=225,
			[3]=300,
		},
}




EvaluGrowthCoe={	--成长率评分系数
[1]=1,		--攻击成长率
[2]=0.8,	--防御成长率
[3]=0.7,	--生命成长率
}

EvaluAptCoe={	--资质评分系数
[1]=800,	--攻击资质
[2]=600,	--防御资质
[3]=500,	--生命资质
}







--宠物进化提升属性并发放技能卷轴
function PetEvolution(player_id, pet_index, pet_tid)
--	PetAPI.DebugMessage(player_id, "1")
	local EvlveLvl = PetAPI.GetEvolutionLevel(player_id, pet_index)
	PetAPI.SetEvolutionLevel(player_id, pet_index,(EvlveLvl+1))
	local summonLvl=PetAPI.GetSummonLevel(player_id,pet_tid)
--	PetAPI.DebugMessage(player_id, "2")
	if PetEvolve[summonLvl] and PetEvolve[summonLvl][EvlveLvl+1] then
    	local atklow = PetAPI.GetAttackLow(player_id, pet_index)
    	local atkhigh = PetAPI.GetAttackHigh(player_id, pet_index)
    	local def= PetAPI.GetDefense(player_id,pet_index)
        local hp=PetAPI.GetMaxHP(player_id,pet_index)
--        PetAPI.DebugMessage(player_id, "3")
        PetAPI.SetAttackLow(player_id, pet_index, atklow+PetEvolve[summonLvl][EvlveLvl+1][1]*0.9)
    	PetAPI.SetAttackHigh(player_id, pet_index,atkhigh+PetEvolve[summonLvl][EvlveLvl+1][1]*1.1)
		PetAPI.SetDefense(player_id,pet_index,def+PetEvolve[summonLvl][EvlveLvl+1][2])
		PetAPI.SetMaxHP(player_id,pet_index,hp+PetEvolve[summonLvl][EvlveLvl+1][3])
--    	PetAPI.DebugMessage(player_id, "4")
    	if PetSkillBook[summonLvl] then
    		local itable =#PetSkillBook[summonLvl]
 			if itable>0 then 
   				local snx_idx=math.random(itable)
    			local id=PetSkillBook[summonLvl][snx_idx]
    			PetAPI.MasterObtainItem(player_id,id, 1, 0, 0)
 			end
 		end
    	   	
    	--PetAPI.DebugMessage(player_id, "ok")
	else
	   -- PetAPI.DebugMessage(player_id, "er")
	end
end

--计算宠物评分
function PetEvaluation(player_id, pet_index)


	--成长率分
	local   AttGrowth=PetAPI.GetAttackGrowth(player_id, pet_index)
	--PetAPI.DebugMessage(player_id, "攻击成长率分"..AttGrowth)
	local   DefGrowth=PetAPI.GetDefenseGrowth(player_id, pet_index)
	local   HpGrowth=PetAPI.GetHpGrowth(player_id, pet_index)
	local   Growthtotal=AttGrowth*EvaluGrowthCoe[1]+DefGrowth*EvaluGrowthCoe[2]+HpGrowth*EvaluGrowthCoe[3]
    --PetAPI.DebugMessage(player_id, "成长率分为"..Growthtotal)
    
    --资质分
   	local   AttApt=PetAPI.GetAttackAptitude(player_id, pet_index)
	local   DefApt=PetAPI.GetDefenseAptitude(player_id, pet_index)
	local   HpApt=PetAPI.GetHpAptitude(player_id, pet_index)
	local 	Apttotal=AttApt*EvaluAptCoe[1]+DefApt*EvaluAptCoe[2]+HpApt*EvaluAptCoe[3]
	--PetAPI.DebugMessage(player_id, "资质分为"..Apttotal)
	
	--技能分
	--主动技能
	local Skillnum=PetAPI.GetSkillNum(player_id, pet_index)
	local Skilltotal=0
	for i=0,Skillnum-1 do
	    local skillid,skilllevel=PetAPI.GetSkillInfoByIndex(player_id, pet_index,i)
	    local Sumlv=0
	    local score=0
	    if SkillSumLel[skillid] then
	       Sumlv=SkillSumLel[skillid]   --技能的携带等级
	    end
	    if PetSkillScore[Sumlv] and PetSkillScore[Sumlv][skilllevel] then
	       score=PetSkillScore[Sumlv][skilllevel]
	    end
		Skilltotal=Skilltotal+score
	 end
	--PetAPI.DebugMessage(player_id, "技能分为"..Skilltotal)
    --设置
    
    --被动技能
    Skillnum=PetAPI.GetPassiveSkillNum(player_id, pet_index)
	local PassiveSkilltotal=0
	for i=0,Skillnum-1 do
	    local Passiveskillid,Passiveskilllevel=PetAPI.GetPassiveSkillInfoByIndex(player_id, pet_index,i)
	    local PassiveSumlv=0
	    local Passivescore=0
	    if SkillSumLel[Passiveskillid] then
	       PassiveSumlv=SkillSumLel[Passiveskillid]   --技能的携带等级
	    end
	    if PetSkillScore[PassiveSumlv] and PetSkillScore[PassiveSumlv][Passiveskilllevel] then
	       Passivescore=PetSkillScore[PassiveSumlv][Passiveskilllevel]
	    end
		PassiveSkilltotal=PassiveSkilltotal+Passivescore
	 end
	--PetAPI.DebugMessage(player_id, "技能分为"..Skilltotal)
    --设置
    
    local total=Growthtotal+Apttotal+Skilltotal+PassiveSkilltotal
        --PetAPI.DebugMessage(player_id, "总分为"..total)
    PetAPI.SetEvaluation(player_id, pet_index,total)

end




function DebugMsg(player_id)
	--PetAPI.DebugMessage(player_id, "2011-9-29")
end
