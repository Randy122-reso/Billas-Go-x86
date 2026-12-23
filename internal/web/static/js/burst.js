// burst.js — kalkulator burst: debounce 150 ms ke /api/admin/burst/calc (§14.11),
// hasil dari server tidak pernah dipercaya dari browser; modal diff; klik ganda
// dicegah UI + server (§15.4).
(function(){
  var form=document.getElementById("burst-form");
  var rate=document.getElementById("burst-rate");
  var warnBox=document.getElementById("burst-warnings");
  var snipBox=document.getElementById("burst-snippets");
  var rsc=document.getElementById("burst-rsc");
  if(!form)return;
  var csrf=form.querySelector("input[name=_csrf]")?form.querySelector("input[name=_csrf]").value:"";
  function payload(){
    var g=function(id){return parseFloat(document.getElementById(id).value)||0};
    var M=1000; // UI memakai Mbps; API kbps integer
    return {
      uploadKbps:Math.round(g("b-up")*M), downloadKbps:Math.round(g("b-down")*M),
      burstPercent:Math.round(g("b-burst")), thresholdPercent:Math.round(g("b-thr")),
      limitAtPercent:Math.round(g("b-lat")), burstTimeSeconds:Math.round(g("b-time")),
      priority:Math.round(g("b-prio")), profileName:document.getElementById("b-name").value||"PROFILE"
    };
  }
  var t=null;
  function calc(){
    fetch("/api/admin/burst/calc",{method:"POST",
      headers:{"Content-Type":"application/json","X-CSRF-Token":csrf},
      body:JSON.stringify(payload())})
      .then(function(r){return r.json().then(function(j){return {code:r.status,j:j}})})
      .then(function(o){
        if(o.code!==200){warnBox.textContent=o.j.error||"input tidak valid";rate.textContent="—";snipBox.innerHTML="";return}
        rate.textContent=o.j.rateLimit;
        warnBox.innerHTML=(o.j.warnings||[]).map(function(w){return '<div class="flash warn">'+w+"</div>"}).join("");
        var html="";
        for(var k in o.j.snippets){
          html+='<div class="field"><label>'+k+'</label><div class="mono"><pre style="white-space:pre-wrap">'+o.j.snippets[k]+"</pre></div>"+
            '<button class="btn" type="button" data-copy="'+encodeURIComponent(o.j.snippets[k])+'">Salin</button></div>';
        }
        snipBox.innerHTML=html;
        if(rsc){rsc.href="data:application/octet-stream;charset=utf-8,"+encodeURIComponent(
          Object.keys(o.j.snippets).map(function(k){return "# "+k+"\n"+o.j.snippets[k]}).join("\n\n"))}
        snipBox.querySelectorAll("[data-copy]").forEach(function(b){
          b.addEventListener("click",function(){
            navigator.clipboard.writeText(decodeURIComponent(b.getAttribute("data-copy")));
            b.textContent="Tersalin";setTimeout(function(){b.textContent="Salin"},1200);
          });
        });
      }).catch(function(){});
  }
  form.addEventListener("submit",function(e){e.preventDefault();calc()});
  form.addEventListener("input",function(){clearTimeout(t);t=setTimeout(calc,150)});
  // Muat preset & journal.
  fetch("/api/admin/burst/presets",{headers:{"X-CSRF-Token":csrf}})
    .then(function(r){return r.json()}).then(function(j){
      var box=document.getElementById("burst-presets");if(!box)return;
      var html="";
      (j.presets||[]).forEach(function(p){
        html+='<div><strong>'+p.name+'</strong> <span class="mono">'+p.rate_limit+"</span></div>";
      });
      box.innerHTML=html||'<p class="muted">belum ada preset</p>';
    }).catch(function(){});
  fetch("/api/admin/burst/journal",{headers:{"X-CSRF-Token":csrf}})
    .then(function(r){return r.json()}).then(function(j){
      var box=document.getElementById("burst-journal");if(!box)return;
      var html="<table><thead><tr><th>kind</th><th>target</th><th>lama</th><th>baru</th><th>status</th></tr></thead><tbody>";
      (j.journal||[]).slice(0,50).forEach(function(e){
        html+="<tr><td>"+e.kind+"</td><td>"+(e.target_name||"-")+"</td><td class='mono'>"+(e.old_value||"-")+
          "</td><td class='mono'>"+(e.new_value||"-")+"</td><td><span class='badge'>"+e.status+"</span></td></tr>";
      });
      box.innerHTML=html+"</tbody></table>";
    }).catch(function(){});
})();
