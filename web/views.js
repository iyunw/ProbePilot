const muted=new Map(), ack=new Set()
const route=i=>nameOf(links[i][0])+' → '+nameOf(links[i][1])
function focusRoute(i){selected=i;mode(0)}
function comparison(i){
 const peers=links.map((_,k)=>k).filter(k=>links[k][1]===links[i][1] && links[k][2]===links[i][2])
 if(peers.length<2)return ''
 return '<hr><b>同目标 · 来源对比</b>'+peers.map(k=>
  '<button style="margin-top:8px;width:100%" class="row" onclick="focusRoute('+k+')">'+nameOf(links[k][0])+'<span class="push" style="color:'+colors[links[k][4]]+'">'+ms(k)+'</span></button>').join('')
}
function matrix(ids){
 const targets=[2,3,4,5]
 return '<table class="matrix"><tr><th>来源 ↓</th>'+targets.map(b=>'<th>'+nameOf(b)+'</th>').join('')+'</tr>'+
 [0,1,2].filter(a=>ids.some(i=>links[i][0]===a)).map(a=>'<tr><th>'+nameOf(a)+'</th>'+targets.map(b=>{
  const k=links.findIndex(l=>l[0]===a && l[1]===b)
  if(k<0||!ids.includes(k))return '<td><small>'+(k>=0?'已过滤':a===b?'—':'未配置')+'</small></td>'
  const c=colors[links[k][4]]
  return '<td><button style="width:100%;background:'+c+'10;color:'+c+';border-color:'+(selected===k?c:'transparent')+'" onclick="pick('+k+')">'+links[k][2]+'<br>'+ms(k)+'</button></td>'
 }).join('')+'</tr>').join('')+'</table>'
}
function timeline(ids){
 return '<div class="panel"><p>09:30 至 10:30 · 每格显示该分钟最严重状态 · 灰色表示无数据</p>'+
 ids.map(i=>'<p>'+route(i)+' · '+links[i][2]+'</p><button class="track" onclick="pick('+i+')">'+
 Array.from({length:60},(_,j)=>{
  const s=j===59?links[i][4]:i===1&&j<4?3:i===3&&j>=12&&j<17?1:i===4&&j===32?2:0
  const time=new Date(Date.UTC(2026,11,14,9,30+j)).toISOString().slice(11,16)
  return '<i title="'+time+' '+(labels[s]||'无数据')+'" style="background:'+(colors[s]||'#ccd4e0')+'"></i>'
 }).join('')+'</button>').join('')+'</div>'
}
function silence(i){
 if(muted.get(i)>Date.now())muted.delete(i)
 else{muted.set(i,Date.now()+1800000);setTimeout(()=>{if(page===2)render()},1800100)}
 render()
}
function extraView(ids){
 if(page===3)return matrix(ids)
 if(page===4)return timeline(ids)
 return ids.map(i=>{
  const s=links[i][4]
  return '<div class="panel"><section><b style="color:'+colors[s]+'">'+labels[s]+'</b><b>'+route(i)+'</b><small class="push">'+(ack.has(i)?'已确认':'待确认')+'</small></section><p>'+
  (s===2?'10:29:48 起连续超时，另外 2 个来源访问正常。':'TCP 连接耗时 168 ms，超过 150 ms 阈值。')+'</p><section><button onclick="focusRoute('+i+')">定位到拓扑</button><button onclick="ack.add('+i+');render()" '+(ack.has(i)?'disabled':'')+'>确认事件</button><button onclick="silence('+i+')">'+(muted.get(i)>Date.now()?'解除静默':'静默 30 分钟')+'</button></section></div>'
 }).join('')+'<p class="panel">演示操作仅当前页面有效。静默期间仍展示故障。</p>'
}
render()
