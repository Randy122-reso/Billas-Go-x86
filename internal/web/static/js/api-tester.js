// api-tester.js — pilihan path whitelist cepat (§15.1).
(function(){
  var sel=document.querySelector("select[name=provider]");
  var path=document.querySelector("input[name=path]");
  if(!sel||!path)return;
  var map={
    tripay:["/api/merchant/balance","/api/payment/list"],
    midtrans:["/v2/orders"],
    xendit:["/v2/invoices","/v2/qr_codes"],
    duitku:["/api/merchant"]
  };
  sel.addEventListener("change",function(){
    var list=map[sel.value]||[];
    path.setAttribute("list","path-list");
    var dl=document.getElementById("path-list")||document.createElement("datalist");
    dl.id="path-list";dl.innerHTML=list.map(function(p){return '<option value="'+p+'">'}).join("");
    if(!dl.isConnected)document.body.appendChild(dl);
  });
})();
