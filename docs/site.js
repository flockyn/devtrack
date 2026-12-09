// DevTrack site: the behaviour of the landing page and the guide layout.
// Everything here is an enhancement: without it every section is visible.
(function () {
    'use strict';
    var root = document.documentElement;
    root.classList.add('js');

    var byId = function (id) { return document.getElementById(id); };
    var clamp = function (x) { return Math.max(0, Math.min(1, x)); };
    var still = window.matchMedia('(prefers-reduced-motion: reduce)');

    // Scroll effects, measured once per frame.
    var measures = [];
    var queued = false;
    var measure = function () {
        queued = false;
        measures.forEach(function (fn) { fn(); });
    };
    var queue = function () {
        if (!queued) { queued = true; requestAnimationFrame(measure); }
    };

    // Nav: a background once the page scrolls, and the link of the section in view.
    var nav = byId('nav');
    var links = nav ? nav.querySelectorAll('[data-section]') : [];
    var sections = ['how', 'why', 'privacy', 'install', 'guides'].map(byId).filter(Boolean);
    if (nav) {
        measures.push(function () {
            nav.classList.toggle('scrolled', window.scrollY > 24);
            var active = '';
            sections.forEach(function (s) { if (s.getBoundingClientRect().top <= 140) active = s.id; });
            links.forEach(function (a) { a.classList.toggle('on', a.dataset.section === active); });
        });
    }

    // The Today view demo: a loop of frames, each a state of the view.
    var tui = byId('tui');
    if (tui) demo(tui);

    function demo(tui) {
        var esc = function (s) { return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;'); };
        var typed = '! Waiting for VPN access 11:00';
        var steps = [
            { rows: 3, sel: 0, prompt: null, preview: false, note: '', dur: 1500 },
            { key: '↑↓', sel: 1, dur: 700 },
            { key: '↑↓', sel: 2, dur: 900 },
            { key: 'i', prompt: '', dur: 500 }
        ];
        for (var n = 1; n <= typed.length; n++) steps.push({ prompt: typed.slice(0, n), dur: 55 });
        steps.push({ dur: 700 });
        steps.push({ key: 'enter', prompt: null, rows: 4, sel: 3, flash: true, note: '✓ Added "Waiting for VPN access"', dur: 1700 });
        steps.push({ key: 'p', preview: true, dur: 1400 });
        steps.push({ key: '↑↓', sel: 1, dur: 1100 });
        steps.push({ key: '↑↓', sel: 2, dur: 1800 });
        steps.push({ key: 'esc', preview: false, note: '', dur: 1200 });

        // A key that opens or closes a panel first lights up in the hints it was pressed in.
        var frames = [];
        var prev = {};
        steps.forEach(function (s) {
            var next = Object.assign({}, prev, { key: null, flash: false }, s);
            if (s.key && s.key !== '↑↓') frames.push(Object.assign({}, prev, { key: s.key, flash: false, dur: 350 }));
            frames.push(next);
            prev = next;
        });
        var stillFrame = frames.findIndex(function (f) { return f.preview; });

        var groups = {
            today: [[['←→', 'day'], ['↑↓', 'select']], [['i', 'quick add'], ['a', 'form'], ['e', 'edit'], ['d', 'delete']],
                [['p', 'preview'], ['r', 'run'], ['s', 'status']], [['?', 'help'], ['q', 'quit']]],
            add: [[['enter', 'add'], ['tab', 'complete'], ['ctrl+f', 'form'], ['esc', 'cancel']]],
            preview: [[['↑↓', 'select']], [['r', 'run daily'], ['esc', 'close']]]
        };
        var dot = function (kind) { return '<span class="k-' + kind + '">●</span> '; };
        var rows = byId('t-rows').children;
        var report = byId('t-report').children;
        var prompt = byId('t-prompt');
        var toggle = byId('demo-toggle');
        var i = 0;
        var timer = 0;
        var playing = false;

        var render = function (f) {
            var adding = f.prompt !== null;
            tui.classList.toggle('preview', f.preview);
            byId('t-crumb').textContent = adding ? ' › Quick add' : f.preview ? ' › Preview' : '';
            byId('t-count').textContent = f.rows;
            byId('t-sum').innerHTML = f.rows + ' entries · ' + dot('commit') + '1 commit · ' + dot('meeting') + '1h meeting' +
                (f.rows > 3 ? ' · ' + dot('blocker') + '1 blocker' : '');
            for (var r = 0; r < rows.length; r++) {
                rows[r].hidden = r >= f.rows;
                rows[r].classList.toggle('sel', r === f.sel && !adding);
                rows[r].classList.toggle('flash', f.flash && r === 3);
            }
            for (var l = 2; l < report.length; l++) report[l].classList.toggle('hl', l - 2 === f.sel);
            prompt.hidden = !adding;
            byId('t-typed').innerHTML = (f.prompt || '').split(/(\s+)/).filter(Boolean).map(function (t, k) {
                var c = k === 0 && /^[!@>]$/.test(t) ? 'k-blocker' : /^\d{1,2}:\d{2}/.test(t) ? 'k-commit' : t[0] === '#' ? 't-amber' : '';
                return '<span class="' + c + '">' + esc(t) + '</span>';
            }).join('');
            byId('t-note').textContent = f.note || ' ';
            var set = adding ? groups.add : f.preview ? groups.preview : groups.today;
            byId('t-hints').innerHTML = set.map(function (g) {
                return g.map(function (h) {
                    return '<span><span class="key' + (h[0] === f.key ? ' hit' : '') + '">' + esc(h[0]) + '</span> ' + h[1] + '</span>';
                }).join('');
            }).join('<span class="sep">│</span>');
        };
        var tick = function () {
            render(frames[i]);
            timer = setTimeout(function () { i = (i + 1) % frames.length; tick(); }, frames[i].dur);
        };
        var play = function (on) {
            clearTimeout(timer);
            playing = on;
            toggle.textContent = on ? '❚❚' : '▶';
            toggle.setAttribute('aria-label', on ? 'Pause the demo' : 'Play the demo');
            if (on) tick();
        };
        var settle = function () {
            if (still.matches) {
                play(false);
                i = stillFrame;
                render(frames[i]);
            } else if (!playing && toggle.getAttribute('aria-label') !== 'Play the demo') {
                play(true);
            }
        };
        toggle.addEventListener('click', function () { play(!playing); });
        if (still.addEventListener) still.addEventListener('change', settle);
        settle();

        // As the demo enters the view it settles from a slight tilt to flat.
        var box = byId('demo');
        measures.push(function () {
            if (still.matches) { box.style.transform = ''; return; }
            var p = clamp((window.innerHeight - box.getBoundingClientRect().top) / (window.innerHeight * 0.7));
            box.style.transform = 'perspective(1600px) rotateX(' + ((1 - p) * 16).toFixed(2) + 'deg) scale(' + (0.9 + 0.1 * p).toFixed(3) + ')';
        });
    }

    // How it works: on wide screens it pins under the nav and steps through the stages.
    var how = byId('how');
    if (how) {
        var inner = byId('how-in');
        var bar = byId('how-bar');
        var steps = how.querySelectorAll('.step');
        measures.push(function () {
            var pin = !still.matches && window.innerWidth >= 760;
            how.classList.toggle('pinned', pin);
            var progress = 1;
            if (pin) {
                var box = how.getBoundingClientRect();
                var nav = parseFloat(getComputedStyle(root).getPropertyValue('--nav')) || 64;
                progress = clamp((nav - box.top) / Math.max(1, box.height - inner.offsetHeight - 112));
            }
            var at = pin ? Math.min(steps.length - 1, Math.floor(progress * steps.length)) : -1;
            bar.style.width = (progress * 100).toFixed(1) + '%';
            steps.forEach(function (s, k) {
                s.classList.toggle('done', at >= 0 && k <= at);
                s.classList.toggle('off', at >= 0 && k !== at);
            });
        });
    }

    // The sections below fade up once as they scroll into view, or at once when jumped past.
    var reveals = Array.prototype.slice.call(document.querySelectorAll('.rv'));
    if (reveals.length && !still.matches) {
        root.classList.add('reveal');
        measures.push(function () {
            reveals = reveals.filter(function (el) {
                if (still.matches || el.getBoundingClientRect().top >= window.innerHeight * 0.88) return true;
                el.classList.add('in');
                return false;
            });
        });
    }

    // Install: one tab per system, each command with a copy button.
    var tabs = document.querySelectorAll('[role="tab"]');
    var pick = function (tab) {
        tabs.forEach(function (t) {
            var on = t === tab;
            t.setAttribute('aria-selected', on);
            t.tabIndex = on ? 0 : -1;
            byId(t.getAttribute('aria-controls')).hidden = !on;
        });
    };
    tabs.forEach(function (tab, k) {
        tab.addEventListener('click', function () { pick(tab); });
        tab.addEventListener('keydown', function (e) {
            var step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
            if (!step) return;
            var next = tabs[(k + step + tabs.length) % tabs.length];
            pick(next);
            next.focus();
        });
    });
    if (tabs.length) pick(tabs[0]);
    document.querySelectorAll('.copy').forEach(function (btn) {
        btn.addEventListener('click', function () {
            var text = btn.parentNode.querySelector('.cmd-text').textContent;
            navigator.clipboard.writeText(text).then(function () {
                btn.textContent = 'Copied';
                clearTimeout(btn.timer);
                btn.timer = setTimeout(function () { btn.textContent = 'Copy'; }, 2000);
            });
        });
    });

    root.classList.toggle('motion', !still.matches);
    if (still.addEventListener) still.addEventListener('change', function () { root.classList.toggle('motion', !still.matches); });

    window.addEventListener('scroll', queue, { passive: true });
    window.addEventListener('resize', queue);
    if (still.addEventListener) still.addEventListener('change', queue);
    measure();
})();
