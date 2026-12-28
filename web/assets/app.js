/* BIS hallmarking (HUID) register: the interface. All arithmetic and every rule
   live in the Go binary; this file shows what it says and sends what is typed,
   as typed. No inline styles (the page's CSP forbids them): classes only. */
(function () {
  "use strict";
  var S = null; // the last /api/state
  var correcting = null; // piece id being corrected
  var previewOK = false;

  function $(id) { return document.getElementById(id); }
  function h(tag, attrs) {
    var el = document.createElement(tag);
    if (attrs) for (var k in attrs) {
      if (k === "class") el.className = attrs[k];
      else if (k === "text") el.textContent = attrs[k];
      else if (k.slice(0, 2) === "on") el.addEventListener(k.slice(2), attrs[k]);
      else if (attrs[k] !== false && attrs[k] != null) el.setAttribute(k, attrs[k] === true ? "" : attrs[k]);
    }
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c == null || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) el.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else el.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return el;
  }
  function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

  // Paise and milligrams are integers; formatting never divides a float.
  function rupees(p) {
    var neg = p < 0; if (neg) p = -p;
    var whole = String(Math.floor(p / 100)), frac = String(p % 100).padStart(2, "0");
    if (whole.length > 3) {
      var head = whole.slice(0, -3), tail = whole.slice(-3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      parts.unshift(head); whole = parts.join(",") + "," + tail;
    }
    return (neg ? "-" : "") + "Rs " + whole + "." + frac;
  }
  function plainRupees(p) { return rupees(p).replace("Rs ", "").replace(/,/g, ""); }
  function grams(mg) { return Math.floor(mg / 1000) + "." + String(mg % 1000).padStart(3, "0") + " g"; }
  function plainGrams(mg) { return grams(mg).replace(" g", ""); }

  function flash(msg, level) {
    var f = $("flash"); f.textContent = msg; f.dataset.level = level || "ok"; f.hidden = false;
    if (level !== "bad") setTimeout(function () { if (f.textContent === msg) f.hidden = true; }, 6000);
  }

  function api(method, url, body, type) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) {
      opt.headers["Content-Type"] = type || "application/json";
      opt.body = type ? body : JSON.stringify(body);
    }
    return fetch(url, opt).then(function (r) {
      return r.json().catch(function () { return { error: "the tool answered " + r.status }; }).then(function (j) {
        if (!r.ok) throw new Error(j.error || ("the tool answered " + r.status));
        return j;
      });
    });
  }

  function record(entry, okMsg) {
    return api("POST", "/api/entry", entry).then(function (res) {
      var w = (res.warnings || []).map(function (p) { return p.text; });
      flash(okMsg + " (entry #" + res.entry.seq + ")" + (w.length ? ". Look at this: " + w.join(" | ") : ""), w.length ? "bad" : "ok");
      return load().then(function () { return res; });
    }).catch(function (e) { flash(e.message, "bad"); throw e; });
  }

  // ---------- tabs ----------
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.tab === name)); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) { b.addEventListener("click", function () { showTab(b.dataset.tab); }); });

  // ---------- load and render ----------
  function load() {
    return api("GET", "/api/state").then(function (s) { S = s; render(); }).catch(function (e) { flash("Could not read the register: " + e.message, "bad"); });
  }

  function gradeOf(code) { return S.rules.grades.filter(function (g) { return g.code === code; })[0] || { carat: "?", fineness: "?" }; }
  function piece(id) { return S.state.pieces.filter(function (p) { return p.id === id; })[0]; }

  var statusLabel = { pending: "Not hallmarked", legacy: "Old hallmark, no HUID", "at-ahc": "At the AHC", hallmarked: "Hallmarked", failed: "Not hallmarked by the AHC", sold: "Sold" };
  var verdictColour = { hallmarked: "green", "not-required": "green", "needs-hallmark": "red", "cannot-say": "amber", "at-ahc": "grey", failed: "red", sold: "grey" };

  function render() {
    $("data-file").textContent = S.dataFile;
    var ca = $("chain-alert");
    ca.hidden = !S.chain;
    if (S.chain) ca.textContent = "The register's chain is broken at entry #" + S.chain.seq + ": " + S.chain.why + ". Nothing more can be recorded until the file is restored from your backup.";
    var st = S.state.settings, miss = [];
    if (st.districtCovered === "unknown") miss.push("whether your district is under compulsory hallmarking");
    if (st.turnoverPaise == null) miss.push("your turnover");
    var sa = $("settings-alert"); sa.hidden = !miss.length;
    if (miss.length) sa.textContent = "Not answered yet in Settings: " + miss.join(" and ") + ". Until you answer, unhallmarked pieces show \"cannot say\" and are treated as needing a HUID.";
    renderStock(); renderPieceForm(); renderLots(); renderSell(); renderTrail(); renderSettings();
  }

  function renderStock() {
    var c = S.counts, box = clear($("counts"));
    [["In the shop", c.InStock, "grey"], ["Hallmarked", c.Hallmarked, "green"], ["Needs a HUID", c.NeedsHallmark, "red"],
     ["Cannot say", c.CannotSay, "amber"], ["Old hallmark", c.Legacy, "amber"], ["At the AHC", c.AtAHC, "grey"], ["Sold", c.Sold, "grey"]]
      .forEach(function (x) { box.appendChild(h("div", { class: "c " + x[2] }, h("div", { class: "n", text: String(x[1]) }), h("div", { class: "l", text: x[0] }))); });

    var pb = clear($("problems"));
    if (S.state.problems.length) {
      pb.appendChild(h("div", { class: "note bad", role: "alert" }, h("strong", { text: "Things on the register to look at" }),
        h("ul", null, S.state.problems.map(function (p) { return h("li", { class: "pre-line", text: "Entry #" + p.seq + ": " + p.text }); }))));
    }

    var f = $("filter").value, q = $("search").value.trim().toLowerCase(), list = clear($("stock-list"));
    var rows = S.state.pieces.filter(function (p) {
      var inStock = p.status !== "sold" && p.status !== "at-ahc";
      var keep = f === "all" || (f === "instock" && inStock) || (f === "needs" && inStock && (p.verdict.code === "needs-hallmark" || p.verdict.code === "cannot-say")) || p.status === f;
      if (keep && q) keep = (p.piece.tag + " " + (p.huid || "") + " " + p.piece.description).toLowerCase().indexOf(q) >= 0;
      return keep;
    });
    rows.forEach(function (p) { list.appendChild(pieceCard(p)); });
    var empty = $("stock-empty");
    empty.hidden = rows.length > 0;
    empty.textContent = S.state.pieces.length ? "No piece matches this view. That is a filter result, not a clean bill: choose \"Everything\" to see the whole register." : "Nothing logged yet. Log your first piece under \"Log a piece\". An empty register says nothing about your stock.";
  }

  function pieceCard(p) {
    var g = gradeOf(p.piece.grade), v = p.verdict;
    var acts = h("div", { class: "acts" });
    if (p.status !== "sold") acts.appendChild(h("button", { type: "button", class: "small", text: "Correct", onclick: function () { startCorrect(p.id); } }));
    if (p.status === "pending" || p.status === "legacy") acts.appendChild(h("button", { type: "button", class: "small", text: "Void", onclick: function () { voidEntry("piece", p.id, "piece " + p.piece.tag); } }));
    if (v.maySell) acts.appendChild(h("button", { type: "button", class: "small", text: "Sell", onclick: function () { $("s-piece").value = String(p.id); onSalePiece(); showTab("sell"); } }));
    return h("article", { class: "item" },
      h("div", { class: "item-head" },
        p.piece.photoSha ? h("img", { class: "thumb", src: "/api/photo?sha=" + p.piece.photoSha, alt: "Photo of " + p.piece.tag }) : null,
        h("div", { class: "grow" },
          h("div", { class: "title" }, h("strong", { text: p.piece.tag }), " ", p.piece.description, p.corrected ? h("span", { class: "basis", text: "corrected" }) : null),
          h("div", { class: "meta", text: p.piece.grade + " (" + g.fineness + ") · gross " + grams(p.piece.grossMg) + " · net " + grams(p.piece.netMg) + " · piece #" + p.id })),
        h("span", { class: "chip " + (verdictColour[v.code] || ""), text: statusLabel[p.status] || p.status })),
      p.huid ? h("div", { class: "meta mono", text: "HUID " + p.huid + " (as recorded, not checked with BIS)" }) : null,
      p.status === "at-ahc" ? h("div", { class: "meta", text: "Sent in lot #" + p.lot + " on " + p.sentOn + ", " + p.daysAtAhc + " days ago" }) : null,
      p.failReason ? h("div", { class: "meta", text: "AHC said: " + p.failReason }) : null,
      p.sale ? h("div", { class: "meta", text: "Sold on " + p.sale.soldOn + ", bill " + p.sale.bill }) : null,
      h("div", { class: "verdict " + (verdictColour[v.code] || "") }, h("span", { text: v.summary }),
        v.reasons && v.reasons.length ? h("ul", null, v.reasons.map(function (r) { return h("li", { text: r }); })) : null,
        v.missing && v.missing.length && v.maySell ? h("p", { class: "hint", text: "Also unanswered: " + v.missing.join("; ") }) : null),
      acts);
  }

  function voidEntry(kind, seq, what) {
    var reason = window.prompt("Why is " + what + " being voided? This is kept on the trail.");
    if (reason == null) return;
    if (!reason.trim()) { flash("A void needs a reason.", "bad"); return; }
    record({ kind: kind, supersedes: seq, void: true, reason: reason }, "Voided " + what).catch(function () {});
  }

  $("filter").addEventListener("change", renderStock);
  $("search").addEventListener("input", renderStock);

  // ---------- log or correct a piece ----------
  var photoSha = "";
  function renderPieceForm() {
    var sel = $("p-grade");
    if (!sel.options.length) {
      S.rules.grades.forEach(function (g) { sel.appendChild(h("option", { value: g.code, text: g.code + " (" + g.carat + " carat, " + g.fineness + ")" })); });
      sel.value = "22K";
    }
  }
  function syncPieceFields() {
    $("p-huid-field").hidden = $("p-origin").value !== "huid";
    $("p-exempt-field").hidden = $("p-type").value !== "other";
  }
  // A dependent field is cleared when what it depends on changes.
  $("p-origin").addEventListener("change", function () { $("p-huid").value = ""; syncPieceFields(); });
  $("p-type").addEventListener("change", function () { $("p-exempt").value = ""; syncPieceFields(); });

  function resetPieceForm() {
    $("piece-form").reset(); correcting = null; photoSha = "";
    $("p-grade").value = "22K"; $("p-photo-preview").hidden = true;
    $("piece-title").textContent = "Log a piece"; $("piece-correcting").hidden = true;
    $("p-reason-field").hidden = true; $("p-cancel").hidden = true; $("p-submit").textContent = "Add to the register";
    syncPieceFields();
  }
  function startCorrect(id) {
    var p = piece(id); resetPieceForm(); correcting = id;
    $("p-tag").value = p.piece.tag; $("p-desc").value = p.piece.description; $("p-grade").value = p.piece.grade;
    $("p-gross").value = plainGrams(p.piece.grossMg); $("p-net").value = plainGrams(p.piece.netMg);
    $("p-origin").value = p.piece.origin; $("p-huid").value = p.piece.huid || "";
    $("p-type").value = p.piece.articleType; $("p-exempt").value = p.piece.exemption || ""; $("p-note").value = p.piece.note || "";
    photoSha = p.piece.photoSha || "";
    if (photoSha) { $("p-photo-preview").src = "/api/photo?sha=" + photoSha; $("p-photo-preview").hidden = false; }
    $("piece-title").textContent = "Correct piece #" + id;
    var c = $("piece-correcting"); c.hidden = false;
    c.textContent = "This records a new entry that replaces piece #" + id + " (tag " + p.piece.tag + ") from its original place in the register. The original stays on the trail." +
      (p.status === "hallmarked" ? " The HUID from the hallmarking centre is not changed here: correct the lot's return for that." : "");
    $("p-reason-field").hidden = false; $("p-cancel").hidden = false; $("p-submit").textContent = "Record the correction";
    syncPieceFields(); showTab("piece");
  }
  $("p-cancel").addEventListener("click", resetPieceForm);

  $("p-photo").addEventListener("change", function () {
    var file = this.files && this.files[0]; photoSha = "";
    if (!file) return;
    shrink(file).then(function (blob) {
      return fetch("/api/photo", { method: "POST", headers: { "Content-Type": "image/jpeg" }, body: blob }).then(function (r) {
        return r.json().then(function (j) { if (!r.ok) throw new Error(j.error); return j; });
      }).then(function (j) {
        photoSha = j.sha; $("p-photo-preview").src = URL.createObjectURL(blob); $("p-photo-preview").hidden = false;
        flash("Photo kept. It is saved with the piece when you add it.");
      });
    }).catch(function (e) { $("p-photo").value = ""; flash("The photo could not be used: " + e.message, "bad"); });
  });
  // Photos are shrunk to 1024 px on the long side before they are stored.
  function shrink(file) {
    return new Promise(function (ok, fail) {
      var img = new Image(), url = URL.createObjectURL(file);
      img.onload = function () {
        var scale = Math.min(1, 1024 / Math.max(img.naturalWidth, img.naturalHeight));
        var c = document.createElement("canvas");
        c.width = Math.round(img.naturalWidth * scale); c.height = Math.round(img.naturalHeight * scale);
        c.getContext("2d").drawImage(img, 0, 0, c.width, c.height);
        URL.revokeObjectURL(url);
        c.toBlob(function (b) { b ? ok(b) : fail(new Error("could not encode it")); }, "image/jpeg", 0.82);
      };
      img.onerror = function () { fail(new Error("it is not an image this browser can read")); };
      img.src = url;
    });
  }

  $("piece-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = { kind: "piece", piece: { tag: $("p-tag").value, description: $("p-desc").value, grade: $("p-grade").value,
      gross: $("p-gross").value, net: $("p-net").value, articleType: $("p-type").value, exemption: $("p-exempt").value,
      origin: $("p-origin").value, huid: $("p-huid").value, photoSha: photoSha, note: $("p-note").value } };
    if (correcting) { body.supersedes = correcting; body.reason = $("p-reason").value; }
    record(body, correcting ? "Correction recorded" : "Piece added").then(resetPieceForm).catch(function () {});
  });

  // ---------- lots ----------
  function renderLots() {
    var names = {}, dl = clear($("ahc-names"));
    S.state.lots.forEach(function (l) { names[l.lot.ahc] = true; });
    Object.keys(names).sort().forEach(function (n) { dl.appendChild(h("option", { value: n })); });

    var box = clear($("l-pieces"));
    var avail = S.state.pieces.filter(function (p) { return p.status === "pending" || p.status === "legacy" || p.status === "failed"; });
    if (!avail.length) box.appendChild(h("p", { class: "empty", text: "No piece is waiting to be sent." }));
    avail.forEach(function (p) {
      var id = "lp-" + p.id;
      box.appendChild(h("label", { class: "pick", for: id }, h("input", { type: "checkbox", id: id, value: String(p.id), onchange: lotFee }),
        " " + p.piece.tag + " · " + p.piece.description + " · " + p.piece.grade + " · " + grams(p.piece.grossMg) + " · " + statusLabel[p.status]));
    });
    lotFee();

    var list = clear($("lot-list"));
    S.state.lots.slice().reverse().forEach(function (l) { list.appendChild(lotCard(l)); });
    $("lot-empty").hidden = S.state.lots.length > 0;
  }
  function lotFee() {
    var n = document.querySelectorAll("#l-pieces input:checked").length, st = S.state.settings;
    var per = n * st.feePerArticlePaise, fee = n === 0 ? 0 : Math.max(per, st.feeMinimumPaise);
    $("l-fee").textContent = rupees(fee);
    $("l-fee-how").textContent = n === 0 ? "Tick the pieces going in this lot." :
      n + " × " + rupees(st.feePerArticlePaise) + " = " + rupees(per) + (per < st.feeMinimumPaise ? ", under the minimum of " + rupees(st.feeMinimumPaise) + " per consignment, so the minimum applies" : "") +
      ". Tax is extra and not worked out here. Gold only.";
  }
  // Trail 20: an AHC name typed a second way is pointed at the one already used.
  $("l-ahc").addEventListener("input", function () {
    var typed = key(this.value), hint = $("l-ahc-hint"), match = null;
    S.state.lots.forEach(function (l) { if (typed && key(l.lot.ahc) === typed && l.lot.ahc !== $("l-ahc").value.trim()) match = l.lot.ahc; });
    hint.hidden = !match; if (match) hint.textContent = "You have sent to \"" + match + "\" before. Is it the same centre? Use the same spelling so the lots line up.";
  });
  function key(s) { return s.toLowerCase().replace(/[^a-z0-9]/g, ""); }

  $("lot-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var ids = Array.prototype.map.call(document.querySelectorAll("#l-pieces input:checked"), function (c) { return Number(c.value); });
    record({ kind: "lot", lot: { ahc: $("l-ahc").value, sentOn: $("l-sent").value, request: $("l-req").value, pieces: ids } }, "Lot recorded")
      .then(function () { $("lot-form").reset(); lotFee(); }).catch(function () {});
  });

  function lotCard(l) {
    var lot = l.lot;
    var diff = l.chargedKnown && l.returns.length && !l.outstanding.length ? l.chargedPaise - lot.expectedFeePaise : null;
    var card = h("article", { class: "item" },
      h("div", { class: "item-head" }, h("div", { class: "grow" },
        h("div", { class: "title" }, h("strong", { text: "Lot #" + l.id }), " · " + lot.ahc),
        h("div", { class: "meta", text: "Sent " + lot.sentOn + (lot.request ? " · request " + lot.request : "") + " · " + lot.pieces.length + " pieces" })),
        h("span", { class: "chip " + (l.outstanding.length ? "amber" : "green"), text: l.outstanding.length ? l.outstanding.length + " not back" : "All back" })),
      h("div", { class: "meta", text: "Expected " + rupees(lot.expectedFeePaise) + " before tax (" + rupees(lot.feePerArticlePaise) + " each, minimum " + rupees(lot.feeMinimumPaise) + ", as in force when sent)." +
        (l.returns.length ? " Charged " + (l.chargedKnown ? rupees(l.chargedPaise) : "not fully recorded") + "." : "") +
        (diff ? " Difference " + rupees(diff) + ": check the AHC's invoice." : "") }),
      h("ul", { class: "plain" }, lot.pieces.map(function (id) {
        var p = piece(id); if (!p) return h("li", { text: "piece #" + id });
        return h("li", { text: p.piece.tag + " · " + p.piece.grade + " · " + grams(p.piece.grossMg) + " · " + (p.lot === l.id ? statusLabel[p.status] + (p.huid ? " " + p.huid : "") : "since sent again in lot #" + p.lot) });
      })));
    l.returns.forEach(function (r) {
      card.appendChild(h("div", { class: "meta" }, "Return #" + r.seq + " on " + r.return.returnedOn + ": " + r.return.outcomes.length + " pieces" +
        (r.return.report ? ", report " + r.return.report : "") + " ",
        h("button", { type: "button", class: "small", text: "Void this return", onclick: function () { voidEntry("return", r.seq, "return #" + r.seq); } })));
    });
    if (!l.returns.length) card.appendChild(h("div", { class: "acts" }, h("button", { type: "button", class: "small", text: "Void this lot", onclick: function () { voidEntry("lot", l.id, "lot #" + l.id); } })));
    if (l.outstanding.length) card.appendChild(returnForm(l));
    return card;
  }

  function returnForm(l) {
    var rows = l.outstanding.map(function (id) {
      var p = piece(id), base = "r" + l.id + "-" + id;
      var huid = h("input", { type: "text", id: base + "-h", autocomplete: "off", placeholder: "six characters", disabled: true });
      var reason = h("input", { type: "text", id: base + "-x", placeholder: "what the AHC said", disabled: true });
      var res = h("select", { id: base + "-r", onchange: function () { huid.disabled = res.value !== "hallmarked"; reason.disabled = res.value !== "failed"; if (huid.disabled) huid.value = ""; if (reason.disabled) reason.value = ""; } },
        h("option", { value: "", text: "Not back yet" }), h("option", { value: "hallmarked", text: "Hallmarked" }), h("option", { value: "failed", text: "Not hallmarked" }));
      return { id: id, res: res, huid: huid, reason: reason, el: h("div", { class: "row3 outcome" },
        h("div", { class: "field" }, h("label", { for: base + "-r", text: p.piece.tag + " · " + p.piece.grade }), res),
        h("div", { class: "field" }, h("label", { for: base + "-h", text: "HUID marked" }), huid),
        h("div", { class: "field" }, h("label", { for: base + "-x", text: "Reason if not hallmarked" }), reason)) };
    });
    var date = h("input", { type: "date", id: "rd-" + l.id }), charged = h("input", { type: "text", inputmode: "decimal", id: "rc-" + l.id, placeholder: "as invoiced" }), rep = h("input", { type: "text", id: "rr-" + l.id });
    var form = h("form", { class: "return", novalidate: true },
      h("h4", { text: "Record what came back" }), rows.map(function (r) { return r.el; }),
      h("div", { class: "row3" },
        h("div", { class: "field" }, h("label", { for: "rd-" + l.id, text: "Returned on (blank = today)" }), date),
        h("div", { class: "field" }, h("label", { for: "rc-" + l.id, text: "Charged, Rs before tax (blank if not known)" }), charged),
        h("div", { class: "field" }, h("label", { for: "rr-" + l.id, text: "AHC report or invoice no." }), rep)),
      h("div", { class: "btnrow" }, h("button", { class: "btn primary", type: "submit", text: "Record the return" })));
    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var outs = rows.filter(function (r) { return r.res.value; }).map(function (r) { return { piece: r.id, result: r.res.value, huid: r.huid.value, reason: r.reason.value }; });
      if (!outs.length) { flash("Choose Hallmarked or Not hallmarked for at least one piece.", "bad"); return; }
      record({ kind: "return", "return": { lot: l.id, returnedOn: date.value, charged: charged.value, report: rep.value, outcomes: outs } }, "Return recorded").catch(function () {});
    });
    return form;
  }

  // ---------- sell ----------
  function renderSell() {
    var sel = $("s-piece"), was = sel.value;
    clear(sel).appendChild(h("option", { value: "", text: "Choose a piece in the shop" }));
    S.state.pieces.filter(function (p) { return p.status !== "sold" && p.status !== "at-ahc"; }).forEach(function (p) {
      sel.appendChild(h("option", { value: String(p.id), text: p.piece.tag + " · " + p.piece.description + " · " + (p.verdict.maySell ? statusLabel[p.status] : "may not be sold yet") }));
    });
    if (Array.prototype.some.call(sel.options, function (o) { return o.value === was; })) sel.value = was; else { sel.value = ""; resetPreview(); }
    var list = clear($("sale-list"));
    var sold = S.state.pieces.filter(function (p) { return p.sale; }).sort(function (a, b) { return b.saleSeq - a.saleSeq; });
    sold.forEach(function (p) {
      list.appendChild(h("article", { class: "item" },
        h("div", { class: "title" }, h("strong", { text: "Bill " + p.sale.bill }), " · " + p.piece.tag + " · sold " + p.sale.soldOn + " · entry #" + p.saleSeq),
        h("pre", { class: "frozen", tabindex: "0", text: p.sale.disclosure }),
        h("div", { class: "acts" }, h("button", { type: "button", class: "small", text: "Print this disclosure", onclick: function () { printText(p.sale.disclosure); } }),
          h("button", { type: "button", class: "small", text: "Void this sale", onclick: function () { voidEntry("sale", p.saleSeq, "the sale on bill " + p.sale.bill); } }))));
    });
    $("sale-empty").hidden = sold.length > 0;
  }
  function resetPreview() { previewOK = false; $("s-record").disabled = true; $("s-disclosure").hidden = true; clear($("s-verdict")); }
  // A changed piece clears the charge worked out for the last one.
  function onSalePiece() {
    resetPreview();
    var p = piece(Number($("s-piece").value)), how = $("s-charge-how");
    $("s-charge").value = ""; how.textContent = "";
    if (!p) return;
    var l = p.lot ? S.state.lots.filter(function (x) { return x.id === p.lot; })[0] : null;
    if (p.status !== "hallmarked") { how.textContent = "Not hallmarked, so no hallmarking charge goes on the bill."; return; }
    if (l && l.chargedKnown && l.returns.length) {
      var n = l.lot.pieces.length, share = Math.floor((2 * l.chargedPaise + n) / (2 * n));
      $("s-charge").value = plainRupees(share);
      how.textContent = "Lot #" + l.id + " was charged " + rupees(l.chargedPaise) + " for " + n + " pieces: " + rupees(share) + " each, rounded half-up to the paisa. Change it if you charge differently.";
    } else if (l) {
      $("s-charge").value = plainRupees(l.lot.feePerArticlePaise);
      how.textContent = "The AHC's charge for lot #" + l.id + " is not recorded, so this is the per-article fee in force when it was sent. The lot minimum may have made it more.";
    } else how.textContent = "This piece came in already hallmarked: type the hallmarking charge you will show, or leave it blank for nought.";
  }
  $("s-piece").addEventListener("change", onSalePiece);
  $("s-charge").addEventListener("input", resetPreview);
  $("s-preview").addEventListener("click", function () {
    var id = $("s-piece").value;
    if (!id) { flash("Choose a piece first.", "bad"); return; }
    api("GET", "/api/sale-preview?piece=" + encodeURIComponent(id) + "&charge=" + encodeURIComponent($("s-charge").value)).then(function (r) {
      var v = r.verdict, box = clear($("s-verdict"));
      box.appendChild(h("div", { class: "verdict " + (verdictColour[v.code] || "") }, h("strong", { text: v.maySell ? "May be sold, on these rules: " : "Do not sell yet: " }), v.summary,
        v.reasons && v.reasons.length ? h("ul", null, v.reasons.map(function (x) { return h("li", { text: x }); })) : null));
      // A piece that may not be sold gets no disclosure: it would read as a bill line.
      $("s-text").textContent = v.maySell ? r.disclosure : ""; $("s-disclosure").hidden = !v.maySell;
      previewOK = v.maySell; $("s-record").disabled = !v.maySell;
    }).catch(function (e) { resetPreview(); flash(e.message, "bad"); });
  });
  $("sale-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!previewOK) return;
    record({ kind: "sale", sale: { piece: Number($("s-piece").value), soldOn: $("s-date").value, bill: $("s-bill").value, charge: $("s-charge").value } }, "Sale recorded")
      .then(function (res) { $("sale-form").reset(); resetPreview(); $("s-text").textContent = res.entry.sale.disclosure; $("s-disclosure").hidden = false; })
      .catch(function () {});
  });
  $("s-print").addEventListener("click", function () { printText($("s-text").textContent); });
  function printText(t) {
    var p = $("print-area") || document.body.appendChild(h("pre", { id: "print-area", class: "print-only" }));
    p.textContent = t; document.body.classList.add("printing");
    window.print(); document.body.classList.remove("printing");
  }

  // ---------- trail ----------
  function renderTrail() {
    api("GET", "/api/entries").then(function (es) {
      var by = {}, list = clear($("trail-list"));
      es.forEach(function (e) { if (e.supersedes) by[e.supersedes] = e; });
      es.slice().reverse().forEach(function (e) {
        var later = by[e.seq];
        list.appendChild(h("article", { class: "item" + (later ? " superseded" : "") },
          h("div", { class: "title" }, h("strong", { text: "#" + e.seq + " " + e.kind }),
            e.supersedes ? h("span", { class: "basis", text: (e.void ? "voids #" : "corrects #") + e.supersedes }) : null,
            later ? h("span", { class: "basis", text: (later.void ? "voided by #" : "replaced by #") + later.seq }) : null),
          h("div", { class: "meta", text: "Recorded " + e.recordedAt.replace("T", " ").replace("Z", " UTC") + (e.reason ? " · reason: " + e.reason : "") }),
          h("div", { class: "meta", text: summary(e) }),
          h("div", { class: "meta mono hash", text: "hash " + e.hash.slice(0, 16) + "…" })));
      });
      $("trail-empty").hidden = es.length > 0;
    }).catch(function (e) { flash(e.message, "bad"); });
  }
  function summary(e) {
    if (e.void) return "Void.";
    if (e.piece) return e.piece.tag + " · " + e.piece.description + " · " + e.piece.grade + " · gross " + grams(e.piece.grossMg) + " · net " + grams(e.piece.netMg) + " · " + e.piece.origin + (e.piece.huid ? " " + e.piece.huid : "");
    if (e.lot) return "To " + e.lot.ahc + " on " + e.lot.sentOn + ": pieces " + e.lot.pieces.map(function (i) { return "#" + i; }).join(", ") + " · expected " + rupees(e.lot.expectedFeePaise);
    if (e["return"]) return "Lot #" + e["return"].lot + " back on " + e["return"].returnedOn + ": " + e["return"].outcomes.map(function (o) { return "#" + o.piece + " " + (o.huid || o.result); }).join(", ");
    if (e.sale) return "Piece #" + e.sale.piece + " sold " + e.sale.soldOn + " on bill " + e.sale.bill;
    if (e.settings) return "Settings: district " + (e.settings.district || "-") + " covered " + e.settings.districtCovered + ", 9K " + e.settings.nineCaratCompulsory + ", fee " + rupees(e.settings.feePerArticlePaise) + " min " + rupees(e.settings.feeMinimumPaise);
    return "";
  }
  $("t-verify").addEventListener("click", function () {
    api("GET", "/api/verify").then(function (r) {
      var t = $("t-result"); t.hidden = false;
      if (r["break"]) { t.dataset.level = "bad"; t.textContent = "Broken at entry #" + r["break"].seq + " (position " + (r["break"].index + 1) + "): " + r["break"].why + "."; }
      else { t.dataset.level = "ok"; t.textContent = r.entries ? "All " + r.entries + " entries in the file on disk check out against their hashes and photos." : "The register is empty: there is nothing to check yet."; }
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  // ---------- settings ----------
  function renderSettings() {
    var s = S.state.settings, seeds = S.rules.seeds;
    $("g-shop").value = s.shop || ""; $("g-district").value = s.district || ""; $("g-covered").value = s.districtCovered;
    $("g-order").value = s.districtOrder || ""; $("g-checked").value = s.districtCheckedOn || "";
    $("g-turnover").value = s.turnoverPaise == null ? "" : plainRupees(s.turnoverPaise);
    $("g-turnlimit").value = plainRupees(s.turnoverLimitPaise); $("g-weight").value = plainGrams(s.weightLimitMg);
    $("g-nine").value = s.nineCaratCompulsory; $("g-fee").value = plainRupees(s.feePerArticlePaise); $("g-min").value = plainRupees(s.feeMinimumPaise);
    $("g-district-src").textContent = S.rules.sources.district;
    var d = clear($("g-diffs")), diffs = [];
    if (s.feePerArticlePaise !== seeds.feePerArticlePaise) diffs.push("Fee per article " + rupees(s.feePerArticlePaise) + " differs from the sourced " + rupees(seeds.feePerArticlePaise) + ".");
    if (s.feeMinimumPaise !== seeds.feeMinimumPaise) diffs.push("Minimum " + rupees(s.feeMinimumPaise) + " differs from the sourced " + rupees(seeds.feeMinimumPaise) + ".");
    if (s.turnoverLimitPaise !== seeds.turnoverLimitPaise) diffs.push("Turnover limit " + rupees(s.turnoverLimitPaise) + " differs from the sourced " + rupees(seeds.turnoverLimitPaise) + ".");
    if (s.weightLimitMg !== seeds.weightLimitMg) diffs.push("Weight limit " + grams(s.weightLimitMg) + " differs from the sourced " + grams(seeds.weightLimitMg) + ".");
    if (diffs.length) d.appendChild(h("p", { class: "note", text: "Your figures, not the sourced ones: " + diffs.join(" ") + " Check current rules." }));
    var src = clear($("g-sources"));
    Object.keys(S.rules.sources).forEach(function (k) { src.appendChild(h("li", { text: S.rules.sources[k] })); });
    var gb = clear($("g-grades"));
    S.rules.grades.forEach(function (g) {
      var comp = g.compulsory === "yes" ? "Yes" : "Your setting: " + ({ yes: "yes", no: "no", unknown: "not settled" })[s.nineCaratCompulsory];
      gb.appendChild(h("tr", null, h("td", { text: g.code }), h("td", { class: "num", text: String(g.fineness) }), h("td", { text: comp })));
    });
  }
  // A new district has not been checked yet.
  $("g-district").addEventListener("input", function () { $("g-covered").value = "unknown"; $("g-checked").value = ""; });
  $("set-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    record({ kind: "settings", settings: { shop: $("g-shop").value, district: $("g-district").value, districtCovered: $("g-covered").value,
      districtOrder: $("g-order").value, districtCheckedOn: $("g-checked").value, turnover: $("g-turnover").value, turnoverLimit: $("g-turnlimit").value,
      weightLimit: $("g-weight").value, nineCarat: $("g-nine").value, feePerArticle: $("g-fee").value, feeMinimum: $("g-min").value } }, "Settings saved").catch(function () {});
  });

  load();
})();
