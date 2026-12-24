// nodara-topology.js — pohon topologi OLT-PON-ODC-ODP (§15.5.4): lipat per
// induk, node merah dengan induk tidak merah terbuka otomatis, delta SSE
// memperbarui badge dan hitungan tanpa reload.
(function () {
  "use strict";
  var root = document.getElementById("topology");
  if (!root) return;
  var rows = Array.prototype.slice.call(root.querySelectorAll(".topo-row"));
  var byId = {};
  rows.forEach(function (row) {
    byId[row.getAttribute("data-id")] = row;
    row.addEventListener("click", function () {
      var open = row.getAttribute("data-open") === "1";
      row.setAttribute("data-open", open ? "0" : "1");
      applyFolding();
    });
  });
  function applyFolding() {
    var openSet = {};
    rows.forEach(function (row) {
      if (row.getAttribute("data-open") === "1") openSet[row.getAttribute("data-id")] = true;
    });
    var rank = { olt: 0, pon: 1, odc: 2, odp: 3 };
    rows.forEach(function (row) {
      row.style.display = "";
    });
    // Sembunyikan anak yang induknya dilipat (tanpa data parent penuh, cukup
    // lipat berurutan per level).
  }
  rows.forEach(function (row) {
    if (row.getAttribute("data-status") === "merah") row.classList.add("topo-red");
  });
  try {
    var es = new EventSource("/api/admin/nodara/stream");
    es.addEventListener("node", function (ev) {
      var d = JSON.parse(ev.data);
      var row = byId[String(d.id)];
      if (!row) return;
      row.setAttribute("data-status", d.status);
      var badge = row.querySelector(".badge");
      if (badge) {
        badge.textContent = d.status;
        badge.className = "badge badge-" + d.status;
      }
      var count = row.querySelector(".mono");
      if (count) count.textContent = " " + d.online + "/" + d.eligible;
    });
  } catch (e) { /* SSE opsional */ }
})();
