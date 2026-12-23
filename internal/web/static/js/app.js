// app.js — countdown voucher + konfirmasi aksi berbahaya (§15.1).
(function(){
  function fmt(s){
    var d=Math.floor(s/86400),h=Math.floor((s%86400)/3600),m=Math.floor((s%3600)/60),x=s%60;
    if(d>0)return d+" hari "+h+" jam "+m+" menit";
    var p=function(n){return (n<10?"0":"")+n};
    return p(h)+":"+p(m)+":"+p(x);
  }
  document.querySelectorAll(".countdown[data-expires]").forEach(function(el){
    var exp=Date.parse(el.getAttribute("data-expires").replace(" ","T")+"+07:00");
    if(isNaN(exp)){el.textContent="";return}
    function tick(){
      var s=Math.floor((exp-Date.now())/1000);
      if(s<=0){el.textContent="Sudah berakhir";return}
      el.textContent="Berakhir dalam "+fmt(s);
      setTimeout(tick,1000);
    }
    tick();
  });
  // Konfirmasi aksi berbahaya.
  document.querySelectorAll("form.inline .btn.danger").forEach(function(b){
    b.addEventListener("click",function(e){
      if(!confirm("Yakin menjalankan aksi ini?")){e.preventDefault()}
    });
  });
  // Form beli paket: kirim JSON lalu redirect ke halaman pembayaran ringkas.
  document.querySelectorAll("form.buy").forEach(function(f){
    f.addEventListener("submit",function(e){
      e.preventDefault();
      var btn=f.querySelector("button");btn.disabled=true;
      fetch("/api/pay/create",{method:"POST",headers:{"Content-Type":"application/json"},
        body:JSON.stringify({packageCode:f.dataset.package})})
        .then(function(r){return r.json()})
        .then(function(j){
          if(j.paymentUrl){location.href=j.paymentUrl;return}
          if(j.orderId){location.href="/api/pay/status/"+j.orderId.replace(/^/,"").replace("/api/pay/status/","");}
          location.reload();
        })
        .catch(function(){f.submit()});
    });
  });
})();
