// nodara-map.js — peta GPS ODP dan pelanggan Modul 11 (§15.5.2-3):
// layer jalan/satelit, marker ODP kotak berlabel kode tampil, pelanggan
// lingkaran kecil, cluster zoom jauh, SSE delta tanpa reload, panel ODP
// (pelanggan di bawahnya, assign, mentitik, mode perawatan). Viewer dibaca saja.
(function () {
  "use strict";
  if (typeof L === "undefined" || !window.NODARA_TILE) return;
  var cfg = window.NODARA_TILE;

  var map = L.map("nodara-map").setView([cfg.centerLat, cfg.centerLng], cfg.zoom);
  var base = {};
  if (cfg.url) {
    base.jalan = L.tileLayer(cfg.url, { attribution: cfg.attribution, maxZoom: 19 }).addTo(map);
  }
  if (cfg.satUrl) {
    base.satelit = L.tileLayer(cfg.satUrl, { attribution: cfg.satAttribution, maxZoom: 19 });
  }
  L.control.layers(base).addTo(map);

  var cluster = L.markerClusterGroup();
  map.addLayer(cluster);
  var odpMarkers = {};   // id -> marker
  var custMarkers = {};  // id -> marker
  var nodes = {};
  var customers = {};
  var statusColor = {
    hijau: "#22a55f", kuning: "#e0b400", kuning_tua: "#c07f00",
    merah: "#d43c2a", abu: "#8b8b8b"
  };

  function odpIcon(status) {
    var c = statusColor[status] || statusColor.abu;
    return L.divIcon({
      className: "", iconSize: [18, 18],
      html: '<div style="width:18px;height:18px;background:' + c +
        ';border:2px solid #fff;border-radius:2px;box-shadow:0 0 3px rgba(0,0,0,.6)"></div>'
    });
  }
  function custIcon(online) {
    var c = online ? "#22a55f" : "#d43c2a";
    return L.divIcon({
      className: "", iconSize: [10, 10],
      html: '<div style="width:10px;height:10px;background:' + c + ';border:1px solid #fff;border-radius:50%"></div>'
    });
  }

  function openPanel(nodeId) {
    var panel = document.getElementById("map-panel");
    var body = document.getElementById("map-panel-body");
    var n = nodes[nodeId];
    if (!n || !body) return;
    var html = "<h3>" + (n.displayCode || n.name || "") + "</h3>" +
      "<p class='muted'>" + (n.wilayah || "") + (n.suffix ? " " + n.suffix : "") + "</p>" +
      "<p>Eligible " + n.eligible + " — online " + n.online + " — offline " + n.offline +
      " — status <b>" + n.status + "</b></p><ul>";
    Object.keys(customers).forEach(function (cid) {
      var c = customers[cid];
      if (c.odpId !== nodeId) return;
      html += "<li>" + (c.name || c.pppoeUsername) + " — " + (c.online ? "online" : "offline") +
        (c.onuStatus ? " (ONU " + c.onuStatus + ")" : "") + "</li>";
    });
    html += "</ul>";
    if (!cfg.viewer) {
      html += "<form method='post' action='/api/admin/nodara/customers/0/assign'>" +
        "<input type='hidden' name='_csrf' value='" + window.CSRF + "'>" +
        "<input type='hidden' name='odp_id' value='" + nodeId + "'>" +
        "<input name='customer_ids' placeholder='customer_ids (koma)'>" +
        "<button class='btn' type='submit'>Assign massal</button></form>" +
        "<form method='post' action='/api/admin/nodara/maintenance'>" +
        "<input type='hidden' name='_csrf' value='" + window.CSRF + "'>" +
        "<input type='hidden' name='action' value='start'>" +
        "<input type='hidden' name='node_id' value='" + nodeId + "'>" +
        "<input name='reason' placeholder='alasan perawatan'>" +
        "<button class='btn' type='submit'>Mode perawatan</button></form>";
    }
    body.innerHTML = html;
    panel.hidden = false;
  }
  var closeBtn = document.getElementById("map-panel-close");
  if (closeBtn) closeBtn.addEventListener("click", function () {
    document.getElementById("map-panel").hidden = true;
  });

  function renderAll() {
    cluster.clearLayers();
    Object.keys(odpMarkers).forEach(function (id) { map.removeLayer(odpMarkers[id]); });
    Object.keys(custMarkers).forEach(function (id) { map.removeLayer(custMarkers[id]); });
    odpMarkers = {}; custMarkers = {};
    Object.values(nodes).forEach(function (n) {
      if (n.latitude === null || n.latitude === undefined || n.type !== "odp") return;
      var m = L.marker([n.latitude, n.longitude], { icon: odpIcon(n.status) })
        .bindTooltip((n.displayCode || n.name) + " " + n.online + "/" + n.eligible);
      m.on("click", function () { openPanel(n.id); });
      odpMarkers[n.id] = m; cluster.addLayer(m);
    });
    Object.values(customers).forEach(function (c) {
      if (c.latitude === null || c.latitude === undefined) return;
      var m = L.marker([c.latitude, c.longitude], { icon: custIcon(c.online) })
        .bindTooltip(c.pppoeUsername || c.name || String(c.id));
      custMarkers[c.id] = m; cluster.addLayer(m);
    });
  }

  function applyFilters() {
    var status = (document.getElementById("f-status") || {}).value || "";
    var wilayah = ((document.getElementById("f-wilayah") || {}).value || "").toLowerCase();
    var onlyOffline = !!(document.getElementById("f-offline") || {}).checked;
    Object.values(nodes).forEach(function (n) {
      var m = odpMarkers[n.id];
      if (!m) return;
      var show = (!status || n.status === status) && (!wilayah || (n.wilayah || "").toLowerCase().indexOf(wilayah) >= 0);
      show ? cluster.addLayer(m) : cluster.removeLayer(m);
    });
    Object.values(customers).forEach(function (c) {
      var m = custMarkers[c.id];
      if (!m) return;
      var show = onlyOffline ? !c.online : true;
      show ? cluster.addLayer(m) : cluster.removeLayer(m);
    });
  }
  ["f-status", "f-wilayah", "f-offline"].forEach(function (id) {
    var el = document.getElementById(id);
    if (el) el.addEventListener("change", applyFilters);
  });

  fetch("/api/admin/nodara/snapshot", { credentials: "same-origin" })
    .then(function (r) { return r.json(); })
    .then(function (d) {
      (d.nodes || []).forEach(function (n) { nodes[n.id] = n; });
      (d.customers || []).forEach(function (c) { customers[c.id] = c; });
      renderAll(); applyFilters();
    }).catch(function () { });

  try {
    var es = new EventSource("/api/admin/nodara/stream");
    es.addEventListener("node", function (ev) {
      var d = JSON.parse(ev.data); var n = nodes[d.id];
      if (n) {
        n.status = d.status; n.eligible = d.eligible; n.online = d.online; n.offline = d.offline;
        var m = odpMarkers[d.id];
        if (m) m.setIcon(odpIcon(d.status));
        applyFilters();
      }
    });
    es.addEventListener("customer", function (ev) {
      var d = JSON.parse(ev.data); var c = customers[d.id];
      if (c) { c.online = d.online; var m = custMarkers[d.id]; if (m) m.setIcon(custIcon(d.online)); }
    });
  } catch (e) { /* SSE opsional */ }

  // Mentitik: klik peta saat tidak viewer → tampilkan usulan wilayah.
  if (!cfg.viewer) {
    map.on("click", function (ev) {
      var lat = ev.latlng.lat.toFixed(6), lng = ev.latlng.lng.toFixed(6);
      var body = new URLSearchParams({ kind: "node", latitude: lat, longitude: lng, _csrf: window.CSRF || "" });
      fetch("/api/admin/nodara/points/suggest-wilayah", {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: body
      }).then(function (r) { return r.json(); }).then(function (d) {
        var panel = document.getElementById("map-panel");
        var el = document.getElementById("map-panel-body");
        if (!panel || !el) return;
        el.innerHTML = "<h3>Mentitik node</h3><p class='mono'>" + lat + ", " + lng + "</p>" +
          "<form method='post' action='/api/admin/nodara/nodes/0/point'>" +
          "<input type='hidden' name='_csrf' value='" + window.CSRF + "'>" +
          "Node ID <input name='id' required><br>" +
          "Latitude <input name='latitude' value='" + lat + "'><br>" +
          "Longitude <input name='longitude' value='" + lng + "'><br>" +
          "Wilayah <input name='wilayah' value='" + (d.wilayah || "") + "'><br>" +
          "Suffix <input name='suffix' value='" + (d.suffix || "") + "' size='3'><br>" +
          "<label><input type='checkbox' name='wilayah_manual' value='1'> manual</label><br>" +
          "<button class='btn primary' type='submit'>Simpan titik</button></form>" +
          "<p class='muted'>Usulan wilayah dari waris tetangga; bisa diedit.</p>";
        panel.hidden = false;
      }).catch(function () { });
    });
  }
})();
