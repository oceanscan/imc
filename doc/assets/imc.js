/* IMC reference documentation. Copyright 2025 OceanScan - Marine Systems & Technology, Lda. */
(function () {
  'use strict';

  var IMC = window.IMC = {};
  var docEl = document.documentElement;
  var root = docEl.getAttribute('data-root') || '';
  var page = docEl.getAttribute('data-page') || 'index.html';
  var version = docEl.getAttribute('data-version') || '';

  function h(tag, attrs, text) {
    var e = document.createElement(tag);
    if (attrs) for (var k in attrs) if (attrs[k] != null) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    return e;
  }
  function store(key, value) {
    try {
      if (value === undefined) return localStorage.getItem(key);
      localStorage.setItem(key, value);
    } catch (e) { /* storage unavailable */ }
    return null;
  }
  function loadScript(src, done) {
    var s = h('script', { src: src });
    s.onload = function () { done(true); };
    s.onerror = function () { done(false); };
    document.head.appendChild(s);
  }
  function typing(e) {
    var t = e.target;
    return t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
  }

  /* Sidebar ---------------------------------------------------------------- */

  IMC.renderNav = function () {
    var nav = document.getElementById('nav');
    var data = window.IMC_NAV;
    if (!nav || !data) return;
    nav.textContent = '';

    var guide = h('ul', { 'class': 'nav-guide' });
    data.guide.forEach(function (g) {
      var a = h('a', { href: root + g[1] }, g[0]);
      if (g[1] === page) a.className = 'current';
      guide.appendChild(h('li')).appendChild(a);
    });
    nav.appendChild(guide);

    var current = null;
    data.cats.forEach(function (c) {
      var catPage = 'category/' + c.s + '.html';
      var det = h('details', { 'class': 'nav-cat', 'data-cat': c.s });
      var sum = h('summary');
      var title = h('a', { href: root + catPage }, c.n);
      if (catPage === page) { title.className = 'current'; det.open = true; }
      sum.appendChild(title);
      sum.appendChild(h('span', { 'class': 'n' }, String(c.m.length)));
      det.appendChild(sum);
      var ul = h('ul', { 'class': 'nav-msgs' });
      c.m.forEach(function (m) {
        var path = 'messages/' + m[0] + '.html';
        var a = h('a', { href: root + path, title: m[2] + (m[3] ? ' (deprecated)' : '') });
        a.appendChild(h('span', null, m[0]));
        a.appendChild(h('span', { 'class': 'id' }, String(m[1])));
        if (m[3]) a.className = 'dep';
        if (path === page) { a.className += ' current'; det.open = true; current = a; }
        a.setAttribute('data-q', (m[0] + ' ' + m[2] + ' ' + m[1]).toLowerCase());
        ul.appendChild(h('li')).appendChild(a);
      });
      det.appendChild(ul);
      nav.appendChild(det);
    });
    nav.appendChild(h('p', { 'class': 'nav-empty', hidden: '' }, 'No messages match.'));

    if (current) {
      var side = document.getElementById('sidebar');
      requestAnimationFrame(function () {
        side.scrollTop = current.offsetTop - side.clientHeight / 3;
      });
    }
  };

  function filterNav(q) {
    q = q.trim().toLowerCase();
    var any = false;
    document.querySelectorAll('#nav .nav-cat').forEach(function (det) {
      var shown = 0;
      det.querySelectorAll('.nav-msgs a').forEach(function (a) {
        var ok = !q || a.getAttribute('data-q').indexOf(q) >= 0;
        a.parentNode.hidden = !ok;
        if (ok) shown++;
      });
      det.hidden = q && !shown;
      if (q) det.open = shown > 0;
      else det.open = !!det.querySelector('.current');
      if (shown) any = true;
    });
    var empty = document.querySelector('#nav .nav-empty');
    if (empty) empty.hidden = any;
  }

  /* Search ----------------------------------------------------------------- */

  var KINDS = { message: 'Message', field: 'Field', constant: 'Constant', type: 'Type', group: 'Group', page: 'Page', category: 'Category' };
  var WEIGHT = { page: 22, category: 20, message: 18, group: 12, type: 12, field: 4, constant: 2 };
  var search = { el: null, input: null, list: null, index: null, results: [], active: 0, loading: false };

  function buildSearch() {
    var ov = h('div', { 'class': 'search-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Search' });
    var box = h('div', { 'class': 'search-box' });
    var row = h('div', { 'class': 'search-input-row' });
    row.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/></svg>';
    var input = h('input', { type: 'search', placeholder: 'Message, field, constant or ID', autocomplete: 'off', spellcheck: 'false', 'aria-label': 'Search' });
    row.appendChild(input);
    row.appendChild(h('kbd', null, 'Esc'));
    var list = h('ul', { 'class': 'search-results', role: 'listbox' });
    var foot = h('div', { 'class': 'search-foot' });
    foot.innerHTML = '<span><kbd>↑</kbd> <kbd>↓</kbd> move</span><span><kbd>Enter</kbd> open</span><span><kbd>Esc</kbd> close</span>';
    box.appendChild(row); box.appendChild(list); box.appendChild(foot);
    ov.appendChild(box);
    document.body.appendChild(ov);
    ov.addEventListener('mousedown', function (e) { if (e.target === ov) closeSearch(); });
    input.addEventListener('input', runSearch);
    input.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowDown') { e.preventDefault(); setActive(search.active + 1); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); setActive(search.active - 1); }
      else if (e.key === 'Enter') {
        var r = search.results[search.active];
        if (r) { e.preventDefault(); go(r[3]); }
      } else if (e.key === 'Escape') { closeSearch(); }
    });
    search.el = ov; search.input = input; search.list = list;
  }

  function go(path) {
    closeSearch();
    location.href = root + path;
  }

  IMC.openSearch = function () {
    if (!search.el) buildSearch();
    search.el.classList.add('open');
    search.input.focus();
    search.input.select();
    if (!search.index && !search.loading) {
      search.loading = true;
      loadScript(root + 'search.js', function () {
        search.loading = false;
        search.index = (window.IMC_SEARCH || []).map(function (e) {
          return { e: e, l: e[1].toLowerCase(), d: e[2].toLowerCase() };
        });
        runSearch();
      });
    }
    runSearch();
  };

  function closeSearch() {
    if (search.el) search.el.classList.remove('open');
  }

  function runSearch() {
    var list = search.list;
    var q = search.input.value.trim().toLowerCase();
    list.textContent = '';
    if (!search.index) {
      list.appendChild(h('li', { 'class': 'search-empty' }, 'Loading…'));
      return;
    }
    if (!q) {
      list.appendChild(h('li', { 'class': 'search-empty' }, 'Type a message name, a field such as EstimatedState.depth, a constant such as ESTA_BOOT, or an ID.'));
      search.results = [];
      return;
    }
    var toks = q.split(/[\s]+/);
    var scored = [];
    search.index.forEach(function (x) {
      var s = 0;
      for (var i = 0; i < toks.length; i++) {
        if (x.l.indexOf(toks[i]) < 0 && x.d.indexOf(toks[i]) < 0) return;
      }
      var tail = x.l.slice(x.l.lastIndexOf('.') + 1);
      if (x.l === q || tail === q) s += 100;
      else if (x.l.indexOf(q) === 0 || tail.indexOf(q) === 0) s += 60;
      else if (x.l.indexOf(q) >= 0) s += 30;
      else if (x.d.indexOf(q) >= 0) s += 10;
      if (x.e[4] && x.e[4] === q) s += 140;
      s += WEIGHT[x.e[0]] || 0;
      s -= x.l.length * 0.15;
      scored.push([s, x.e]);
    });
    scored.sort(function (a, b) { return b[0] - a[0]; });
    search.results = scored.slice(0, 60).map(function (x) { return x[1]; });
    if (!search.results.length) {
      list.appendChild(h('li', { 'class': 'search-empty' }, 'Nothing matches “' + search.input.value.trim() + '”.'));
      return;
    }
    search.results.forEach(function (e, i) {
      var li = h('li', { role: 'option' });
      var a = h('a', { href: root + e[3] });
      a.appendChild(h('span', { 'class': 'kind' }, KINDS[e[0]] || e[0]));
      a.appendChild(highlight(e[1], toks));
      a.appendChild(h('span', { 'class': 'detail' }, e[2]));
      a.addEventListener('mousemove', function () { if (search.active !== i) setActive(i); });
      a.addEventListener('click', function () { closeSearch(); });
      li.appendChild(a);
      list.appendChild(li);
    });
    setActive(0);
  }

  function highlight(text, toks) {
    var span = h('span', { 'class': 'label' });
    var lower = text.toLowerCase();
    var marks = new Array(text.length);
    toks.forEach(function (t) {
      var k = t ? lower.indexOf(t) : -1;
      if (k >= 0) for (var j = k; j < k + t.length; j++) marks[j] = true;
    });
    var buf = '', on = false;
    function flush() {
      if (!buf) return;
      span.appendChild(on ? h('mark', null, buf) : document.createTextNode(buf));
      buf = '';
    }
    for (var i = 0; i < text.length; i++) {
      if (!!marks[i] !== on) { flush(); on = !!marks[i]; }
      buf += text[i];
    }
    flush();
    return span;
  }

  function setActive(i) {
    var items = search.list.querySelectorAll('li[role=option]');
    if (!items.length) return;
    i = (i + items.length) % items.length;
    if (items[search.active]) items[search.active].classList.remove('active');
    search.active = i;
    items[i].classList.add('active');
    items[i].setAttribute('aria-selected', 'true');
    items[i].scrollIntoView({ block: 'nearest' });
  }

  /* Versions --------------------------------------------------------------- */

  function initVersions() {
    var sel = document.getElementById('version-select');
    if (!sel || !version) return;
    loadScript(root + '../versions.js', function (ok) {
      var list = ok && window.IMC_VERSIONS;
      if (!list || list.length < 2) return;
      list.forEach(function (v) {
        var o = h('option', { value: v.id }, v.label);
        if (v.id === version) o.selected = true;
        sel.appendChild(o);
      });
      sel.hidden = false;
      document.getElementById('version-label').hidden = true;
      sel.addEventListener('change', function () {
        var target = list.filter(function (v) { return v.id === sel.value; })[0];
        if (!target) return;
        var path = page, m;
        if ((m = /^messages\/(.+)\.html$/.exec(page)) && target.messages.indexOf(m[1]) < 0) path = 'index.html';
        if ((m = /^category\/(.+)\.html$/.exec(page)) && target.categories.indexOf(m[1]) < 0) path = 'index.html';
        if (page === 'changes.html' || page === 'groups.html') path = 'index.html';
        location.href = root + '../' + target.id + '/' + path + (path === page ? location.hash : '');
      });
    });
  }

  /* Tables ----------------------------------------------------------------- */

  function initTables() {
    document.querySelectorAll('table.sortable').forEach(function (table) {
      var ths = table.tHead.rows[0].cells;
      Array.prototype.forEach.call(ths, function (th, col) {
        th.tabIndex = 0;
        function sort() {
          var asc = th.getAttribute('aria-sort') !== 'ascending';
          Array.prototype.forEach.call(ths, function (o) { o.removeAttribute('aria-sort'); });
          th.setAttribute('aria-sort', asc ? 'ascending' : 'descending');
          var num = th.getAttribute('data-type') === 'num';
          var body = table.tBodies[0];
          var rows = Array.prototype.slice.call(body.rows);
          rows.sort(function (a, b) {
            var x = a.cells[col], y = b.cells[col];
            var p = x.getAttribute('data-sort') || x.textContent.trim();
            var q = y.getAttribute('data-sort') || y.textContent.trim();
            var r = num ? (parseFloat(p) || 0) - (parseFloat(q) || 0) : p.localeCompare(q);
            return asc ? r : -r;
          });
          rows.forEach(function (r) { body.appendChild(r); });
        }
        th.addEventListener('click', sort);
        th.addEventListener('keydown', function (e) { if (e.key === 'Enter') sort(); });
      });
    });

    var filter = document.getElementById('table-filter');
    var cat = document.getElementById('table-cat');
    var table = document.getElementById('msg-table');
    if (!filter || !table) return;
    var count = document.getElementById('table-count');
    var rows = Array.prototype.slice.call(table.tBodies[0].rows);
    rows.forEach(function (r) { r._q = r.textContent.replace(/\s+/g, ' ').toLowerCase(); });
    function apply() {
      var q = filter.value.trim().toLowerCase().split(/\s+/);
      var c = cat.value, n = 0;
      rows.forEach(function (r) {
        var ok = (!c || r.getAttribute('data-cat') === c) && q.every(function (t) { return r._q.indexOf(t) >= 0; });
        r.hidden = !ok;
        if (ok) n++;
      });
      count.textContent = n === rows.length ? '' : n + ' of ' + rows.length;
      try { history.replaceState(null, '', '#' + encodeURIComponent(filter.value) + (c ? '@' + c : '')); } catch (e) { /* file:// */ }
    }
    var hash = decodeURIComponent(location.hash.slice(1));
    if (hash) {
      var at = hash.lastIndexOf('@');
      if (at >= 0) { cat.value = hash.slice(at + 1); hash = hash.slice(0, at); }
      filter.value = hash;
      apply();
    }
    filter.addEventListener('input', apply);
    cat.addEventListener('change', apply);
  }

  /* Wiring ----------------------------------------------------------------- */

  function toggleTheme() {
    var dark = docEl.getAttribute('data-theme') === 'dark' ||
      (!docEl.getAttribute('data-theme') && matchMedia('(prefers-color-scheme: dark)').matches);
    var next = dark ? 'light' : 'dark';
    docEl.setAttribute('data-theme', next);
    store('imc-theme', next);
  }

  function toggleMenu(open) {
    document.body.classList.toggle('nav-open', open);
  }

  document.addEventListener('click', function (e) {
    var t = e.target.closest && e.target.closest('[data-action]');
    if (!t) return;
    var a = t.getAttribute('data-action');
    if (a === 'search') IMC.openSearch();
    else if (a === 'theme') toggleTheme();
    else if (a === 'menu') toggleMenu(!document.body.classList.contains('nav-open'));
  });

  document.addEventListener('keydown', function (e) {
    if ((e.key === 'k' || e.key === 'K') && (e.ctrlKey || e.metaKey)) { e.preventDefault(); IMC.openSearch(); return; }
    if (e.key === '/' && !typing(e)) { e.preventDefault(); IMC.openSearch(); return; }
    if (e.key === 'Escape') { closeSearch(); toggleMenu(false); }
  });

  // Open the values of a field when its link is followed, and before printing.
  function openTarget() {
    var id = decodeURIComponent(location.hash.slice(1));
    var el = id && document.getElementById(id);
    if (el) el.querySelectorAll('details').forEach(function (d) { d.open = true; });
  }
  window.addEventListener('hashchange', openTarget);
  window.addEventListener('beforeprint', function () {
    document.querySelectorAll('details').forEach(function (d) { d.open = true; });
  });

  document.addEventListener('DOMContentLoaded', function () {
    var f = document.getElementById('nav-filter');
    if (f) f.addEventListener('input', function () { filterNav(f.value); });
    initVersions();
    initTables();
    openTarget();
  });
})();
