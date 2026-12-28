/* Export-Sales VAT Zero-Rating & Refund Pack — the local interface.
 *
 * Every rule lives in the Go package behind /api: this file sends what was
 * typed, as typed, and draws the answers. It parses no amount and computes no
 * figure, so there is no second copy of the arithmetic to drift.
 *
 * Everything is built with createElement and textContent: a buyer's name or
 * a reference is whatever the owner typed, and it goes in as text. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { return byId(id).value; }
  function set(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " and no readable answer"); });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* hundredths → "1,234.56", for amounts that come back from the server */
  function money(m) {
    if (m === undefined || m === null) return "";
    var neg = m < 0; if (neg) m = -m;
    var whole = Math.floor(m / 100).toString(), cents = (m % 100).toString();
    if (cents.length < 2) cents = "0" + cents;
    return (neg ? "-" : "") + whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + "." + cents;
  }
  function rate(r) {
    if (!r) return "";
    var s = Math.floor(r / 1000000) + "." + ("000000" + (r % 1000000)).slice(-6);
    s = s.replace(/0+$/, "");
    while (s.length - s.indexOf(".") < 3) s += "0";
    return s;
  }

  var state = null;

  /* ---------- the quarter selector ---------- */

  function quarterEnd() {
    var y = parseInt(val("q-year"), 10), mo = parseInt(val("q-month"), 10);
    var last = new Date(Date.UTC(y, mo, 0)).getUTCDate();
    return y + "-" + (mo < 10 ? "0" : "") + mo + "-" + last;
  }
  function quarterStart() {
    var y = parseInt(val("q-year"), 10), mo = parseInt(val("q-month"), 10) - 2;
    if (mo < 1) { mo += 12; y -= 1; }
    return y + "-" + (mo < 10 ? "0" : "") + mo + "-01";
  }
  function inQuarter(date) { return !!date && date >= quarterStart() && date <= quarterEnd(); }

  function fillYears() {
    var select = byId("q-year");
    var now = parseInt(state.today.slice(0, 4), 10);
    var years = {};
    for (var y = now - 3; y <= now; y++) years[y] = true;
    state.sales.forEach(function (s) { if (s.invoice.date) years[parseInt(s.invoice.date.slice(0, 4), 10)] = true; });
    var keep = select.value;
    clear(select);
    Object.keys(years).sort().forEach(function (y) {
      var o = el("option", null, y); o.value = y; select.appendChild(o);
    });
    if (keep && years[keep]) { select.value = keep; return; }
    // Default: the last calendar quarter that has closed.
    var t = state.today, yy = parseInt(t.slice(0, 4), 10), mm = parseInt(t.slice(5, 7), 10);
    var q = Math.floor((mm - 1) / 3) * 3; // month ending the previous quarter
    if (q === 0) { q = 12; yy -= 1; }
    if (!years[yy]) { var o = el("option", null, yy); o.value = String(yy); select.insertBefore(o, select.firstChild); }
    select.value = String(yy); byId("q-month").value = String(q);
  }

  function onQuarter() {
    byId("q-span").textContent = "From " + quarterStart() + " to " + quarterEnd() + ". A fiscal-year quarter can end in any month.";
    drawPurchases(); fillQuarterForm();
    var current = currentTab();
    if (current === "claim") runClaim();
    if (current === "packet") runPacket();
  }
  byId("q-year").addEventListener("change", onQuarter);
  byId("q-month").addEventListener("change", onQuarter);

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function currentTab() {
    for (var i = 0; i < tabs.length; i++) if (tabs[i].getAttribute("aria-pressed") === "true") return tabs[i].getAttribute("data-tab");
    return "sales";
  }
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "claim") runClaim();
    if (name === "packet") runPacket();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- load ---------- */

  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      fillYears(); onQuarter();
      drawSales(); drawParams(); fillClaimant(); fillAttributions();
    });
  }

  /* ---------- export sales list ---------- */

  var statusText = { complete: "Substantiated", incomplete: "Incomplete", mismatch: "Does not reconcile" };
  var statusTone = { complete: "green", incomplete: "amber", mismatch: "red" };

  function drawSales() {
    var list = byId("sale-list"); clear(list);
    var counts = { complete: 0, incomplete: 0, mismatch: 0 };
    var sales = state.sales.slice().sort(function (a, b) { return (a.invoice.date || "9") < (b.invoice.date || "9") ? -1 : 1; });
    sales.forEach(function (s) {
      var f = state.findings[s.id];
      counts[f.status]++;
      var card = el("article", "bundle " + statusTone[f.status]);
      var head = el("div", "head");
      head.appendChild(el("span", "chip " + statusTone[f.status], statusText[f.status]));
      head.appendChild(el("span", "name", (s.invoice.number || "(no invoice number)") + " · " + (s.invoice.buyer || "(no buyer)")));
      head.appendChild(el("span", "id", s.id));
      card.appendChild(head);
      var dl = el("dl");
      function item(k, v) { var d = el("div"); d.appendChild(el("dt", null, k)); d.appendChild(el("dd", null, v || "—")); dl.appendChild(d); }
      item("Invoice date", s.invoice.date);
      item("Amount", (s.invoice.currency || "") + " " + money(s.invoice.amountFcHundredths));
      item("PHP", money(s.invoice.amountCentavos) + (s.invoice.phpComputed ? " (from rate)" : ""));
      item("Export declaration", s.declaration.number);
      item(s.transport.kind === "awb" ? "Air waybill" : "Bill of lading", s.transport.number);
      item("Remitted", (s.invoice.currency || "") + " " + money(f.remittedFcHundredths));
      if (f.forexDiffCentavos !== undefined) item("Forex difference", "PHP " + money(f.forexDiffCentavos));
      card.appendChild(dl);
      function bullets(label, xs, cls) {
        if (!xs || !xs.length) return;
        var wrap = el("div", "why " + cls); wrap.appendChild(el("p", "k", label));
        var ul = el("ul"); xs.forEach(function (x) { ul.appendChild(el("li", null, x)); }); wrap.appendChild(ul);
        card.appendChild(wrap);
      }
      bullets("Does not agree", f.problems, "bad");
      bullets("Missing", f.missing, "warn");
      bullets("Notes", f.notes, "info");
      var acts = el("div", "acts");
      var edit = el("button", "btn ghost small", "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { editSale(s); });
      var del = el("button", "btn ghost small danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete export sale " + s.id + " (" + (s.invoice.number || "no number") + ")? This cannot be undone.")) return;
        api("DELETE", "/api/sale?id=" + encodeURIComponent(s.id)).then(load).then(function () { flash("Deleted " + s.id + ".", "ok"); }).catch(fail);
      });
      acts.appendChild(edit); acts.appendChild(del); card.appendChild(acts);
      list.appendChild(card);
    });
    byId("sale-empty").hidden = sales.length > 0;
    var c = byId("sale-counts"); clear(c);
    [["green", counts.complete, "substantiated"], ["amber", counts.incomplete, "incomplete"], ["red", counts.mismatch, "do not reconcile"]].forEach(function (x) {
      var box = el("div", "c " + x[0]); box.appendChild(el("div", "n", x[1])); box.appendChild(el("div", "l", x[2])); c.appendChild(box);
    });
  }

  /* ---------- sale form ---------- */

  var remitFields = [
    ["bank", "Bank", "text"], ["ref", "Credit reference", "text"], ["date", "Date credited", "date"], ["currency", "Currency", "text"],
    ["creditFC", "Whole credit", "text"], ["allocatedFC", "Part for this invoice", "text"], ["chargesFC", "Charges deducted", "text"], ["pesoCredited", "PHP credited", "text"]
  ];
  var remitCount = 0;

  function addRemitLine(r) {
    remitCount++;
    var n = remitCount;
    var box = el("div", "remit");
    var top = el("div", "remit-head");
    top.appendChild(el("span", "k", "Remittance line"));
    var rm = el("button", "btn ghost small", "Remove line"); rm.type = "button";
    rm.addEventListener("click", function () { box.parentNode.removeChild(box); });
    top.appendChild(rm); box.appendChild(top);
    var grid = el("div", "row4");
    remitFields.forEach(function (f) {
      var field = el("div", "field");
      var id = "r" + n + "-" + f[0];
      var label = el("label", null, f[1]); label.htmlFor = id;
      var input = el("input"); input.type = f[2]; input.id = id; input.setAttribute("data-k", f[0]);
      if (f[2] === "text" && f[0] !== "bank" && f[0] !== "ref" && f[0] !== "currency") { input.inputMode = "decimal"; input.placeholder = "0.00"; }
      if (f[0] === "currency") { input.maxLength = 3; input.autocapitalize = "characters"; }
      var v = r ? r[f[0]] : "";
      if (v !== undefined && v !== null) input.value = v;
      field.appendChild(label); field.appendChild(input); grid.appendChild(field);
    });
    box.appendChild(grid);
    byId("remit-lines").appendChild(box);
  }
  byId("remit-add").addEventListener("click", function () { addRemitLine({ currency: val("s-cur").toUpperCase() }); });

  function resetSaleForm() {
    byId("sale-form").reset(); set("s-id", "");
    byId("sale-form-title").textContent = "New export sale";
    clear(byId("remit-lines")); addRemitLine();
  }
  byId("sale-new").addEventListener("click", function () { resetSaleForm(); flash(""); });

  // A rate typed for one currency means nothing for another: clear it.
  byId("s-cur").addEventListener("change", function () { set("s-rate", ""); set("s-php", ""); });

  function editSale(s) {
    resetSaleForm(); clear(byId("remit-lines"));
    set("s-id", s.id);
    byId("sale-form-title").textContent = "Edit export sale " + s.id;
    var i = s.invoice, d = s.declaration, t = s.transport;
    set("s-inv-no", i.number); set("s-inv-date", i.date); set("s-inv-title", i.title || "invoice");
    set("s-buyer", i.buyer); set("s-country", i.country); set("s-cur", i.currency);
    set("s-fc", i.amountFcHundredths ? money(i.amountFcHundredths) : ""); set("s-rate", rate(i.rateMicroPesoPerUnit));
    set("s-php", i.amountCentavos && !i.phpComputed ? money(i.amountCentavos) : "");
    set("s-ed-no", d.number); set("s-ed-date", d.date); set("s-ed-cur", d.currency);
    set("s-ed-val", d.valueFcHundredths ? money(d.valueFcHundredths) : ""); set("s-ed-exp", d.explainedFcHundredths ? money(d.explainedFcHundredths) : "");
    set("s-ed-why", d.explainedReason);
    set("s-tr-kind", t.kind || "bl"); set("s-tr-no", t.number); set("s-tr-date", t.date);
    set("s-notes", s.notes);
    (s.remittances || []).forEach(function (r) {
      addRemitLine({ bank: r.bank, ref: r.ref, date: r.date, currency: r.currency,
        creditFC: r.creditFcHundredths ? money(r.creditFcHundredths) : "", allocatedFC: r.allocatedFcHundredths ? money(r.allocatedFcHundredths) : "",
        chargesFC: r.chargesFcHundredths ? money(r.chargesFcHundredths) : "",
        pesoCredited: r.pesoCreditedCentavos !== undefined ? money(r.pesoCreditedCentavos) : "" });
    });
    if (!s.remittances || !s.remittances.length) addRemitLine();
    show("sale");
  }

  byId("sale-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var remits = [];
    Array.prototype.forEach.call(document.querySelectorAll("#remit-lines .remit"), function (box) {
      var r = {};
      Array.prototype.forEach.call(box.querySelectorAll("input[data-k]"), function (inp) { r[inp.getAttribute("data-k")] = inp.value; });
      remits.push(r);
    });
    var body = {
      id: val("s-id"),
      invoice: { number: val("s-inv-no"), date: val("s-inv-date"), title: val("s-inv-title"), buyer: val("s-buyer"), country: val("s-country"),
        currency: val("s-cur"), amountFC: val("s-fc"), rate: val("s-rate"), amountPHP: val("s-php") },
      declaration: { number: val("s-ed-no"), date: val("s-ed-date"), currency: val("s-ed-cur"), valueFC: val("s-ed-val"),
        explainedFC: val("s-ed-exp"), explainedReason: val("s-ed-why") },
      transport: { kind: val("s-tr-kind"), number: val("s-tr-no"), date: val("s-tr-date") },
      remittances: remits,
      notes: val("s-notes")
    };
    api("PUT", "/api/sale", body).then(function (out) {
      return load().then(function () {
        var f = state.findings[out.id];
        resetSaleForm(); show("sales");
        flash("Saved " + out.id + ": " + statusText[f.status].toLowerCase() + ".", f.status === "complete" ? "ok" : null);
      });
    }).catch(fail);
  });

  /* ---------- purchases ---------- */

  function fillAttributions() {
    var select = byId("p-attr");
    while (select.options.length > 1) select.remove(1);
    state.attributions.forEach(function (a) { var o = el("option", null, a.label); o.value = a.value; select.appendChild(o); });
  }
  function labelOf(list, v) { for (var i = 0; i < list.length; i++) if (list[i].value === v) return list[i].label; return v; }

  function drawPurchases() {
    if (!state) return;
    var list = byId("purchase-list"); clear(list);
    var shown = state.purchases.filter(function (p) { return inQuarter(p.date); }).sort(function (a, b) { return a.date < b.date ? -1 : 1; });
    shown.forEach(function (p) {
      var card = el("article", "bundle");
      var head = el("div", "head");
      head.appendChild(el("span", "name", p.supplier + " · " + p.invoice));
      head.appendChild(el("span", "id", p.id));
      card.appendChild(head);
      var dl = el("dl");
      [["Date", p.date], ["Net PHP", money(p.netCentavos)], ["Input VAT PHP", money(p.vatCentavos)], ["Serves", labelOf(state.attributions, p.attribution)], ["TIN", p.supplierTin]].forEach(function (x) {
        var d = el("div"); d.appendChild(el("dt", null, x[0])); d.appendChild(el("dd", null, x[1] || "—")); dl.appendChild(d);
      });
      card.appendChild(dl);
      var acts = el("div", "acts");
      var edit = el("button", "btn ghost small", "Edit"); edit.type = "button";
      edit.addEventListener("click", function () {
        set("p-id", p.id); set("p-sup", p.supplier); set("p-tin", p.supplierTin); set("p-inv", p.invoice); set("p-date", p.date);
        set("p-net", money(p.netCentavos)); set("p-vat", money(p.vatCentavos)); set("p-attr", p.attribution);
        byId("p-sup").focus();
      });
      var del = el("button", "btn ghost small danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete purchase " + p.id + " (" + p.supplier + ", " + p.invoice + ")?")) return;
        api("DELETE", "/api/purchase?id=" + encodeURIComponent(p.id)).then(load).catch(fail);
      });
      acts.appendChild(edit); acts.appendChild(del); card.appendChild(acts);
      list.appendChild(card);
    });
    byId("purchase-empty").hidden = shown.length > 0;
    var others = state.purchases.length - shown.length;
    if (others > 0) list.appendChild(el("p", "hint", others + " purchase(s) dated in other quarters are not shown."));
  }

  byId("purchase-new").addEventListener("click", function () { byId("purchase-form").reset(); set("p-id", ""); });
  byId("purchase-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { id: val("p-id"), supplier: val("p-sup"), supplierTin: val("p-tin"), invoice: val("p-inv"), date: val("p-date"),
      netPHP: val("p-net"), vatPHP: val("p-vat"), attribution: val("p-attr"), notes: "" };
    api("PUT", "/api/purchase", body).then(function (out) {
      byId("purchase-form").reset(); set("p-id", "");
      return load().then(function () {
        flash("Saved purchase " + out.id + "." + (inQuarter(body.date) ? "" : " It is dated outside the selected quarter, so it is not listed here."), "ok");
      });
    }).catch(fail);
  });

  /* ---------- quarter & claim ---------- */

  function fillQuarterForm() {
    if (!state) return;
    var end = quarterEnd(), q = null;
    state.quarters.forEach(function (x) { if (x.end === end) q = x; });
    q = q || {};
    set("q-zr", q.zeroRatedSalesCentavos !== undefined ? money(q.zeroRatedSalesCentavos) : "");
    set("q-taxable", q.taxableSalesCentavos !== undefined ? money(q.taxableSalesCentavos) : "");
    set("q-exempt", q.exemptSalesCentavos !== undefined ? money(q.exemptSalesCentavos) : "");
    set("q-output", q.outputVatCentavos !== undefined ? money(q.outputVatCentavos) : "");
    set("q-emb", q.embCertification);
  }

  byId("quarter-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { end: quarterEnd(), zeroRatedSales: val("q-zr"), taxableSales: val("q-taxable"), exemptSales: val("q-exempt"), outputVAT: val("q-output"), embCert: val("q-emb"), notes: "" };
    api("PUT", "/api/quarter", body).then(load).then(function () { runClaim(); flash("Saved the figures for the quarter ending " + body.end + ".", "ok"); }).catch(fail);
  });

  function list(host, title, xs, cls) {
    if (!xs || !xs.length) return;
    var box = el("div", "why " + cls); box.appendChild(el("p", "k", title));
    var ul = el("ul"); xs.forEach(function (x) { ul.appendChild(el("li", null, x)); }); box.appendChild(ul); host.appendChild(box);
  }

  function runClaim() {
    var host = byId("claim-out");
    api("GET", "/api/claim?end=" + quarterEnd()).then(function (c) {
      clear(host);
      var head = el("div", "result-primary");
      head.appendChild(el("div", "k", (c.draft.length && !c.blocked.length ? "DRAFT · " : "") + "Refund claim for " + c.quarterStart + " to " + c.quarterEnd));
      if (c.blocked.length) {
        head.classList.add("blocked");
        head.appendChild(el("div", "v", "Not worked out yet"));
        head.appendChild(el("div", "sub", "Nothing below is a refund figure until these are dealt with."));
      } else {
        head.appendChild(el("div", "v", "PHP " + money(c.claimableCentavos)));
        head.appendChild(el("div", "sub", c.zeroReason || ("Input VAT attributable to " + c.countComplete + " substantiated export sale(s)" + (c.capApplied ? ", limited by output VAT." : "."))));
      }
      host.appendChild(head);
      list(host, "Before anything can be worked out", c.blocked, "bad");
      list(host, "Why the packet is a draft", c.draft, "warn");
      list(host, "Look at these", c.warnings.concat(c.purchaseFlags), "info");

      var facts = el("dl", "facts");
      [["Last day to file", c.deadline + (c.expired ? " — passed" : " (" + c.daysLeft + " days)")],
       ["Checklist (RMC 37-2025)", c.checklist === "straddles" ? "Unresolved — quarter straddles the change" : "Annex " + c.checklist],
       ["BIR decides within", c.decisionDays + " days of complete documents"],
       ["After a denial", c.reconsiderDays + " days to ask for reconsideration; then " + c.appealDays + " days to appeal to the CTA"]].forEach(function (x) {
        var d = el("div"); d.appendChild(el("dt", null, x[0])); d.appendChild(el("dd", null, x[1])); facts.appendChild(d);
      });
      host.appendChild(facts);
      host.appendChild(el("p", "hint", c.checklistNote));
      if (!c.blocked.length) host.appendChild(el("p", "hint", "The line-by-line computation is in the Refund packet tab."));
    }).catch(function (err) { clear(host); fail(err); });
  }

  /* ---------- packet ---------- */

  function drawSection(host, s) {
    var sec = el("section", "psec");
    sec.appendChild(el("h3", null, s.heading));
    if (s.note) sec.appendChild(el("p", "hint", s.note));
    if (!s.rows.length) { sec.appendChild(el("p", "empty", "Nothing in this quarter.")); host.appendChild(sec); return; }
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    wrap.setAttribute("role", "region"); wrap.setAttribute("aria-label", s.heading);
    var table = el("table", "breakdown stack " + s.id);
    var thead = el("thead"), tr = el("tr");
    s.columns.forEach(function (c) { tr.appendChild(el("th", null, c)); });
    thead.appendChild(tr); table.appendChild(thead);
    var tbody = el("tbody");
    function row(cells, cls) {
      var r = el("tr", cls);
      cells.forEach(function (v, i) {
        var td = el("td"); td.setAttribute("data-label", s.columns[i] || "");
        if (/^-?[\d,]+\.\d{2,6}$/.test(v)) td.className = "num";
        if (/^\d{4}-\d\d-\d\d$/.test(v)) td.className = "date";
        if (/MISSING|not counted|UNRESOLVED/.test(v)) td.classList.add("flag");
        td.textContent = v; if (!v) td.classList.add("blank");
        r.appendChild(td);
      });
      tbody.appendChild(r);
    }
    s.rows.forEach(function (r) { row(r); });
    if (s.total) row(s.total, "total");
    table.appendChild(tbody); wrap.appendChild(table); sec.appendChild(wrap);
    host.appendChild(sec);
  }

  function runPacket() {
    var host = byId("packet-out");
    var end = quarterEnd();
    byId("csv-sales").href = "/api/packet.csv?end=" + end + "&section=sales";
    byId("csv-purchases").href = "/api/packet.csv?end=" + end + "&section=purchases";
    api("GET", "/api/packet?end=" + end).then(function (p) {
      clear(host);
      host.appendChild(el("p", "stamp " + (p.draft ? "draft" : "work"), p.stamp));
      host.appendChild(el("h2", null, p.title));
      host.appendChild(el("p", "notice", p.notice));
      list(host, p.draft ? "Why it is stamped " + p.stamp : "Before filing", p.reasons.length ? p.reasons : ["Check every row against the documents and the current annex."], p.draft ? "warn" : "info");
      var dl = el("dl", "facts");
      p.header.forEach(function (h) { var d = el("div"); d.appendChild(el("dt", null, h[0])); d.appendChild(el("dd", null, h[1] || "—")); dl.appendChild(d); });
      host.appendChild(dl);
      p.sections.forEach(function (s) { drawSection(host, s); });
    }).catch(function (err) { clear(host); fail(err); });
  }
  byId("print").addEventListener("click", function () { window.print(); });

  /* ---------- settings ---------- */

  function drawParams() {
    var host = byId("param-list"); clear(host);
    state.params.forEach(function (p) {
      var card = el("article", "param " + (p.confirmed ? "ok" : "unconf"));
      var head = el("div", "head");
      head.appendChild(el("span", "chip " + (p.confirmed ? "green" : "amber"), p.confirmed ? "Confirmed" : "Not confirmed"));
      head.appendChild(el("span", "name", p.label));
      card.appendChild(head);
      card.appendChild(el("p", "rule", p.rule));
      card.appendChild(el("p", "src", "Source: " + p.source + " · checked " + p.checked));
      var row = el("div", "prow");
      var id = "param-" + p.key;
      var field = el("div", "field");
      var label = el("label", null, "Value (" + p.unit + ")" + (p.value !== p["default"] ? " — changed from " + p["default"] : "")); label.htmlFor = id;
      var input = el("input"); input.type = "text"; input.id = id; input.value = p.value;
      field.appendChild(label); field.appendChild(input); row.appendChild(field);
      var save = el("button", "btn ghost", "Change"); save.type = "button";
      save.addEventListener("click", function () {
        api("PUT", "/api/param", { key: p.key, value: input.value }).then(load).then(function () { flash("Changed. Confirm it again once checked.", "ok"); }).catch(fail);
      });
      var confirm = el("button", "btn primary", "I checked this against the current rule"); confirm.type = "button";
      confirm.disabled = p.confirmed;
      confirm.addEventListener("click", function () {
        if (input.value !== p.value) { flash("Save the changed value first, then confirm it.", "bad"); return; }
        api("POST", "/api/param/confirm", { key: p.key, value: p.value }).then(load).catch(fail);
      });
      row.appendChild(save); row.appendChild(confirm);
      card.appendChild(row);
      host.appendChild(card);
    });
  }

  function fillClaimant() {
    var select = byId("c-size");
    if (!select.options.length) state.sizes.forEach(function (s) { var o = el("option", null, s.label); o.value = s.value; select.appendChild(o); });
    var c = state.claimant;
    set("c-name", c.name); set("c-tin", c.tin); set("c-rdo", c.rdo); set("c-addr", c.address); set("c-size", c.size || "");
  }
  byId("claimant-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/claimant", { name: val("c-name"), tin: val("c-tin"), rdo: val("c-rdo"), address: val("c-addr"), size: val("c-size") })
      .then(load).then(function () { flash("Saved the claimant.", "ok"); }).catch(fail);
  });

  resetSaleForm();
  load().catch(fail);
})();
