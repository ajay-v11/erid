/*
 * Erid offline board runtime.
 * A small stand-in for the canvas "support.js": enough to render the locked
 * .dc.html boards in a plain browser, from disk, with no network.
 *
 * Supports: <helmet> hoisting, `class Component extends DCLogic` with
 * props (data-props defaults, overridable by URL query, e.g. ?theme=light),
 * state / setState re-render, renderVals(), {{hole}} interpolation in text
 * and attributes, <sc-for list as>, <sc-if value>, on* event attributes.
 * Re-renders are patched into the live DOM (keeps focus and CSS animations).
 * Anything unknown is rendered as plain markup rather than blanking the page.
 */
(function () {
  'use strict';

  function warn() {
    try { console.warn.apply(console, ['[dc]'].concat([].slice.call(arguments))); } catch (e) {}
  }

  // ---------- DCLogic base ----------
  function DCLogic(props) {
    this.props = props || {};
    this.state = {};
  }
  DCLogic.prototype.setState = function (partial, cb) {
    var next = partial;
    if (typeof partial === 'function') {
      try { next = partial.call(this, this.state, this.props); } catch (e) { warn('setState fn failed', e); next = null; }
    }
    if (next && typeof next === 'object') this.state = Object.assign({}, this.state, next);
    if (this.__schedule) this.__schedule(cb);
  };
  DCLogic.prototype.forceUpdate = function (cb) { if (this.__schedule) this.__schedule(cb); };
  DCLogic.prototype.renderVals = function () { return {}; };
  window.DCLogic = DCLogic;

  // ---------- holes ----------
  var HOLE = /\{\{\s*([^}]*?)\s*\}\}/g;
  var SINGLE = /^\s*\{\{\s*([^}]*?)\s*\}\}\s*$/;

  function lookup(expr, scope) {
    if (expr === '') return undefined;
    if (expr === 'true') return true;
    if (expr === 'false') return false;
    if (expr === 'null') return null;
    if (expr === 'undefined') return undefined;
    if (/^-?\d+(\.\d+)?$/.test(expr)) return parseFloat(expr);
    var m = /^(['"])(.*)\1$/.exec(expr);
    if (m) return m[2];
    var neg = false;
    if (expr.charAt(0) === '!') { neg = true; expr = expr.slice(1).trim(); }
    if (!/^[A-Za-z_$][\w$]*(\.[\w$]+)*$/.test(expr)) return undefined; // unsupported expression
    var parts = expr.split('.');
    var cur;
    for (var s = scope; s; s = s.__parent) {
      if (Object.prototype.hasOwnProperty.call(s.vars, parts[0])) { cur = s.vars[parts[0]]; break; }
    }
    for (var i = 1; i < parts.length && cur != null; i++) cur = cur[parts[i]];
    return neg ? !cur : cur;
  }

  function toText(v) {
    if (v == null || v === false) return v === false ? 'false' : '';
    if (typeof v === 'function') return '';
    if (typeof v === 'object') { try { return Array.isArray(v) ? v.join(', ') : ''; } catch (e) { return ''; } }
    return String(v);
  }

  function interp(str, scope) {
    return str.replace(HOLE, function (_, e) {
      try { return toText(lookup(e, scope)); } catch (err) { return ''; }
    });
  }

  // raw value if the whole string is one hole, else interpolated string
  function value(str, scope) {
    var m = SINGLE.exec(str);
    if (m) { try { return lookup(m[1], scope); } catch (e) { return undefined; } }
    return interp(str, scope);
  }

  function truthy(v) {
    if (typeof v === 'string') { var s = v.trim(); return !(s === '' || s === 'false' || s === '0' || s === 'null' || s === 'undefined'); }
    return !!v;
  }

  // ---------- render template -> vnodes ----------
  // vnode: { t: 'text', v } | { t: 'el', tag, ns, attrs: {}, on: {}, props: {}, kids: [] }
  var BOOL_ATTRS = { checked: 1, disabled: 1, selected: 1, hidden: 1, readonly: 1, required: 1, multiple: 1, autofocus: 1, open: 1 };

  function renderNodes(nodes, scope, out) {
    for (var i = 0; i < nodes.length; i++) {
      try { renderNode(nodes[i], scope, out); } catch (e) { warn('node render failed', e); }
    }
    return out;
  }

  function renderNode(n, scope, out) {
    if (n.nodeType === 3) { out.push({ t: 'text', v: n.data.indexOf('{{') > -1 ? interp(n.data, scope) : n.data }); return; }
    if (n.nodeType !== 1) return;
    var tag = n.localName;
    var kids = n.localName === 'template' ? n.content.childNodes : n.childNodes;
    if (tag === 'sc-for') {
      var list = value(n.getAttribute('list') || '', scope);
      var as = (n.getAttribute('as') || 'item').trim();
      var idxName = n.getAttribute('index') || n.getAttribute('index-as');
      if (list && !Array.isArray(list) && typeof list === 'object') list = Object.keys(list).map(function (k) { return list[k]; });
      if (!Array.isArray(list)) return;
      for (var j = 0; j < list.length; j++) {
        var vars = {}; vars[as] = list[j]; vars.$index = j; if (idxName) vars[idxName] = j;
        renderNodes(kids, { vars: vars, __parent: scope }, out);
      }
      return;
    }
    if (tag === 'sc-if') {
      var raw = n.getAttribute('value');
      var v = raw == null ? true : value(raw, scope);
      var not = n.hasAttribute('not') || n.hasAttribute('negate');
      if (truthy(v) !== not) renderNodes(kids, scope, out);
      return;
    }
    if (tag === 'helmet' || tag === 'script') return;
    var vn = { t: 'el', tag: n.tagName, ns: n.namespaceURI, attrs: {}, on: {}, props: {}, kids: [] };
    var at = n.attributes;
    for (var a = 0; a < at.length; a++) {
      var name = at[a].name, txt = at[a].value, lname = name.toLowerCase();
      if (lname.indexOf('hint-') === 0) continue;
      if (/^on[a-z]/.test(lname) && txt.indexOf('{{') > -1) {
        var fn = value(txt, scope);
        if (typeof fn === 'function') vn.on[lname.slice(2)] = fn;
        continue;
      }
      var val = txt.indexOf('{{') > -1 ? value(txt, scope) : txt;
      var isFormEl = (n.localName === 'input' || n.localName === 'textarea' || n.localName === 'select');
      if (isFormEl && lname === 'value') { vn.props.value = val == null ? '' : toText(val); continue; }
      if (isFormEl && lname === 'checked') { vn.props.checked = truthy(val); continue; }
      if (BOOL_ATTRS[lname]) { if (truthy(val) || (txt === '' )) vn.attrs[name] = ''; continue; }
      if (val == null || val === false) continue;
      vn.attrs[name] = typeof val === 'string' ? val : toText(val);
    }
    renderNodes(kids, scope, vn.kids);
    out.push(vn);
  }

  // ---------- patch vnodes into live DOM ----------
  var EVENT_MAP = { change: null, doubleclick: 'dblclick' };

  function eventName(el, key) {
    if (key === 'change') {
      var type = (el.getAttribute('type') || '').toLowerCase();
      if (el.localName === 'select' || type === 'checkbox' || type === 'radio' || type === 'file') return 'change';
      return 'input'; // React-style onChange fires per keystroke
    }
    return EVENT_MAP[key] || key;
  }

  function create(vn) {
    if (vn.t === 'text') return document.createTextNode(vn.v);
    var el = vn.ns && vn.ns !== 'http://www.w3.org/1999/xhtml' ? document.createElementNS(vn.ns, vn.tag) : document.createElement(vn.tag);
    patchEl(el, vn);
    return el;
  }

  function sameKind(live, vn) {
    if (vn.t === 'text') return live.nodeType === 3;
    return live.nodeType === 1 && live.tagName === vn.tag && live.namespaceURI === vn.ns;
  }

  function patchEl(el, vn) {
    var attrs = vn.attrs, k;
    // remove stale attributes
    var cur = el.attributes;
    for (var i = cur.length - 1; i >= 0; i--) {
      if (!Object.prototype.hasOwnProperty.call(attrs, cur[i].name)) el.removeAttribute(cur[i].name);
    }
    for (k in attrs) {
      if (el.getAttribute(k) !== attrs[k]) {
        try { el.setAttribute(k, attrs[k]); } catch (e) { warn('bad attribute', k, e); }
      }
    }
    // properties
    if ('value' in vn.props && el.value !== vn.props.value) el.value = vn.props.value;
    if ('checked' in vn.props && el.checked !== vn.props.checked) el.checked = vn.props.checked;
    // events: one listener per type, reading the latest handler
    var h = el.__dcOn || (el.__dcOn = {});
    var bound = el.__dcBound || (el.__dcBound = {});
    for (k in h) if (!vn.on[k]) h[k] = null;
    for (k in vn.on) {
      h[k] = vn.on[k];
      if (!bound[k]) {
        bound[k] = 1;
        (function (key) {
          el.addEventListener(eventName(el, key), function (ev) {
            var fn = el.__dcOn[key];
            if (!fn) return;
            if (key === 'click' && el.localName === 'a' && (el.getAttribute('href') || '') === '#') ev.preventDefault();
            try { fn(ev); } catch (e) { warn('handler failed', e); }
          });
        })(k);
      }
    }
    if (el.localName === 'textarea' && !('value' in vn.props)) {
      // textarea children are its default text; keep as-is once rendered
      if (!el.__dcInit) { el.__dcInit = 1; patchKids(el, vn.kids); }
      return;
    }
    patchKids(el, vn.kids);
  }

  function patchKids(parent, kids) {
    var live = parent.childNodes;
    for (var i = 0; i < kids.length; i++) {
      var vn = kids[i], node = live[i];
      if (!node) { parent.appendChild(create(vn)); continue; }
      if (!sameKind(node, vn)) { parent.replaceChild(create(vn), node); continue; }
      if (vn.t === 'text') { if (node.data !== vn.v) node.data = vn.v; }
      else patchEl(node, vn);
    }
    while (live.length > kids.length) parent.removeChild(parent.lastChild);
  }

  // ---------- boot ----------
  function parseProps(json) {
    var props = {}, spec = {};
    try { spec = JSON.parse(json || '{}') || {}; } catch (e) { warn('bad data-props', e); }
    Object.keys(spec).forEach(function (k) {
      if (k.charAt(0) === '$') return;
      var d = spec[k];
      props[k] = (d && typeof d === 'object' && 'default' in d) ? d['default'] : d;
    });
    var q;
    try { q = new URLSearchParams(location.search); } catch (e) { q = null; }
    if (q) q.forEach(function (v, k) {
      var d = spec[k];
      if (v === 'true') v = true; else if (v === 'false') v = false;
      else if (d && (d.editor === 'number' || typeof d['default'] === 'number') && !isNaN(+v)) v = +v;
      props[k] = v;
    });
    return { props: props, spec: spec };
  }

  function hoistHelmet(root) {
    var helmets = root.querySelectorAll('helmet');
    for (var i = 0; i < helmets.length; i++) {
      var h = helmets[i];
      while (h.firstChild) {
        var c = h.firstChild;
        h.removeChild(c);
        if (c.nodeType !== 1) continue;
        if (c.localName === 'script') {
          var s = document.createElement('script');
          for (var a = 0; a < c.attributes.length; a++) s.setAttribute(c.attributes[a].name, c.attributes[a].value);
          s.text = c.textContent;
          document.head.appendChild(s);
        } else {
          document.head.appendChild(document.importNode(c, true));
        }
      }
      if (h.parentNode) h.parentNode.removeChild(h);
    }
  }

  function boot() {
    var hosts = document.querySelectorAll('x-dc');
    var script = document.querySelector('script[type="text/x-dc"]');
    for (var i = 0; i < hosts.length; i++) mount(hosts[i], i === 0 ? script : null);
  }

  function mount(host, script) {
    // template source: a <template> wrapped by the build, or the raw children
    var tpl = host.querySelector(':scope > template');
    var frag;
    if (tpl) { frag = tpl.content; host.removeChild(tpl); }
    else {
      var t = document.createElement('template');
      t.innerHTML = host.innerHTML;
      frag = t.content;
      host.innerHTML = '';
    }
    hoistHelmet(frag);
    host.style.display = 'block';

    var parsed = parseProps(script && script.getAttribute('data-props'));
    var comp = null;
    if (script) {
      try {
        var Klass = new Function('DCLogic', script.textContent + '\n;return typeof Component !== "undefined" ? Component : null;')(DCLogic);
        if (Klass) comp = new Klass(parsed.props);
      } catch (e) { warn('component failed to load', e); }
    }
    if (!comp) comp = new DCLogic(parsed.props);
    if (!comp.props) comp.props = parsed.props;
    if (!comp.state) comp.state = {};

    var lastVals = {};
    var pending = false, cbs = [];
    function render() {
      var vals;
      try { vals = comp.renderVals() || {}; lastVals = vals; }
      catch (e) { warn('renderVals failed', e); vals = lastVals; }
      var vnodes = renderNodes(frag.childNodes, { vars: vals, __parent: null }, []);
      try { patchKids(host, vnodes); } catch (e) { warn('patch failed', e); }
    }
    comp.__schedule = function (cb) {
      if (cb) cbs.push(cb);
      if (pending) return;
      pending = true;
      Promise.resolve().then(function () {
        pending = false;
        render();
        var list = cbs; cbs = [];
        list.forEach(function (f) { try { f(); } catch (e) { warn(e); } });
      });
    };
    render();
    document.documentElement.setAttribute('data-dc-ready', '1');
    if (typeof comp.componentDidMount === 'function') { try { comp.componentDidMount(); } catch (e) { warn('componentDidMount failed', e); } }
    window.addEventListener('pagehide', function () {
      if (typeof comp.componentWillUnmount === 'function') { try { comp.componentWillUnmount(); } catch (e) {} }
    });
    window.__dc = comp;
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
  else boot();
})();
