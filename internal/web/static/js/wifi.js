// wifi.js — polling status captive (§15.1: JS hanya polling).
(function(){
  var st=document.getElementById("wifi-status");
  if(!st)return;
  var order=st.getAttribute("data-order");
  if(!order)return;
  var timer=setInterval(function(){
    fetch("/api/wifi/status/"+order).then(function(r){return r.json()}).then(function(j){
      if(j.status==="paid"&&j.voucherUrl){clearInterval(timer);location.href=j.voucherUrl}
      if(j.status==="expired"){clearInterval(timer);st.textContent="Order expired — coba lagi."}
    }).catch(function(){});
  },3000);
  // Form captive: kirim token + paket sebagai JSON.
  var form=document.querySelector("form[data-wifi]");
  if(form){
    form.addEventListener("submit",function(e){
      e.preventDefault();
      var b=form.querySelector("button");b.disabled=true;
      var fd=new FormData(form);
      fetch("/api/wifi/pay/create",{method:"POST",headers:{"Content-Type":"application/json"},
        body:JSON.stringify({token:fd.get("token"),packageCode:fd.get("packageCode")})})
        .then(function(r){return r.json()})
        .then(function(j){
          if(j.orderId){location.href="/wifi?stage=pay&order="+encodeURIComponent(j.orderId)}
          else{b.disabled=false;alert(j.error||"gagal membuat order")}
        })
        .catch(function(){b.disabled=false});
    });
  }
})();
