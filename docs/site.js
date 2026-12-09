// DevTrack site: the behaviour of the landing page and the guide layout.
// Everything here is an enhancement: without it every section is visible.
(function () {
    'use strict';
    var root = document.documentElement;
    root.classList.add('js');

    var byId = function (id) { return document.getElementById(id); };
    var clamp = function (x) { return Math.max(0, Math.min(1, x)); };
    var still = window.matchMedia('(prefers-reduced-motion: reduce)');

    // Scroll effects, once per frame: every measure reads the layout and returns
    // its writes, which run after all the reads.
    var measures = [];
    var queued = false;
    var measure = function () {
        queued = false;
        measures.map(function (read) { return read(); }).forEach(function (write) { if (write) write(); });
    };
    // Changes of reduced motion or of the width, handled before the next measure.
    var settles = [];
    var settle = function () {
        settles.forEach(function (fn) { fn(); });
        queue();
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
            var active = '';
            sections.forEach(function (s) { if (s.getBoundingClientRect().top <= 140) active = s.id; });
            // The last section can't scroll up to the nav: at the bottom of the page it is the one in view.
            if (sections.length && window.innerHeight + window.scrollY >= root.scrollHeight - 2) active = sections[sections.length - 1].id;
            return function () {
                nav.classList.toggle('scrolled', window.scrollY > 24);
                links.forEach(function (a) { a.classList.toggle('on', a.dataset.section === active); });
            };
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
        steps.push({ key: 'enter', prompt: null, rows: 4, sel: 3, flash: true, note: 'Added "Waiting for VPN access"', dur: 1700 });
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
        // The kind each quick add prefix sets, and so its colour.
        var prefixes = { '!': 'blocker', '@': 'meeting', '>': 'next' };
        var dot = function (kind) { return '<span class="k-' + kind + '">●</span> '; };
        var rows = byId('t-rows').children;
        var report = byId('t-report').children;
        var prompt = byId('t-prompt');
        var toggle = byId('demo-toggle');
        var el = { crumb: byId('t-crumb'), count: byId('t-count'), sum: byId('t-sum'), typed: byId('t-typed'), note: byId('t-note'), hints: byId('t-hints') };
        var html = function (node, markup) { if (node.innerHTML !== markup) node.innerHTML = markup; };
        var i = 0;
        var timer = 0;
        var playing = false;
        var paused = false;

        var render = function (f) {
            var adding = f.prompt !== null;
            tui.classList.toggle('preview', f.preview);
            el.crumb.textContent = adding ? ' › Quick add' : f.preview ? ' › Preview' : '';
            el.count.textContent = f.rows;
            html(el.sum, f.rows + ' entries · ' + dot('commit') + '1 commit · ' + dot('meeting') + '1h meeting' +
                (f.rows > 3 ? ' · ' + dot('blocker') + '1 blocker' : ''));
            for (var r = 0; r < rows.length; r++) {
                rows[r].hidden = r >= f.rows;
                rows[r].classList.toggle('sel', r === f.sel && !adding);
                rows[r].classList.toggle('flash', f.flash && r === 3);
            }
            for (var l = 2; l < report.length; l++) report[l].classList.toggle('hl', l - 2 === f.sel);
            prompt.hidden = !adding;
            el.typed.innerHTML = (f.prompt || '').split(/(\s+)/).filter(Boolean).map(function (t, k) {
                var c = k === 0 && prefixes[t] ? 'k-' + prefixes[t] : /^\d{1,2}:\d{2}/.test(t) ? 'k-commit' : t[0] === '#' ? 't-amber' : '';
                return '<span class="' + c + '">' + esc(t) + '</span>';
            }).join('');
            html(el.note, f.note ? '<span class="k-next">✓</span> ' + esc(f.note) : ' ');
            var set = adding ? groups.add : f.preview ? groups.preview : groups.today;
            html(el.hints, set.map(function (g) {
                return g.map(function (h) {
                    return '<span><span class="key' + (h[0] === f.key ? ' hit' : '') + '">' + esc(h[0]) + '</span> ' + h[1] + '</span>';
                }).join('');
            }).join('<span class="sep">│</span>'));
        };
        var tick = function () {
            render(frames[i]);
            timer = setTimeout(function () { i = (i + 1) % frames.length; tick(); }, frames[i].dur);
        };
        // The loop runs unless motion is reduced, the user paused it, or it is
        // off-screen or in a hidden tab; it resumes on the frame it stopped at.
        var inView = true;
        var run = function () {
            var on = !still.matches && !paused && inView && !document.hidden;
            if (on === playing) return;
            clearTimeout(timer);
            playing = on;
            if (on) tick();
        };
        toggle.addEventListener('click', function () {
            paused = !paused;
            toggle.textContent = paused ? '▶' : '❚❚';
            toggle.setAttribute('aria-label', paused ? 'Play the demo' : 'Pause the demo');
            run();
        });
        document.addEventListener('visibilitychange', run);
        if (window.IntersectionObserver) {
            new IntersectionObserver(function (entries) {
                inView = entries[entries.length - 1].isIntersecting;
                run();
            }).observe(tui);
        }
        settles.push(function () {
            run();
            if (still.matches) {
                i = stillFrame;
                render(frames[i]);
            }
        });

        // As the demo enters the view it settles from a slight tilt to flat.
        var box = byId('demo');
        measures.push(function () {
            var p = still.matches ? 1 : clamp((window.innerHeight - box.getBoundingClientRect().top) / (window.innerHeight * 0.7));
            var tilt = p === 1 ? '' : 'perspective(1600px) rotateX(' + ((1 - p) * 16).toFixed(2) + 'deg) scale(' + (0.9 + 0.1 * p).toFixed(3) + ')';
            if (box.style.transform !== tilt) return function () { box.style.transform = tilt; };
        });
    }

    // How it works: on wide screens tall enough to show all of it under the nav,
    // it pins there and steps through the stages.
    var how = byId('how');
    if (how) {
        var inner = byId('how-in');
        var bar = byId('how-bar');
        var steps = how.querySelectorAll('.step');
        var wide = window.matchMedia('(min-width: 760px)');
        var pin = false;
        var top = 0;
        var gap = 0;
        var fit = function () {
            top = parseFloat(getComputedStyle(root).getPropertyValue('--nav')) || 64;
            pin = false;
            if (wide.matches && !still.matches) {
                how.classList.add('pinned');
                pin = inner.offsetHeight <= window.innerHeight - top;
            }
            how.classList.toggle('pinned', pin);
            gap = parseFloat(getComputedStyle(how).paddingBottom) || 0;
        };
        settles.push(fit);
        if (wide.addEventListener) wide.addEventListener('change', settle);
        window.addEventListener('resize', fit);
        measures.push(function () {
            var progress = 1;
            if (pin) {
                var box = how.getBoundingClientRect();
                progress = clamp((top - box.top) / Math.max(1, box.height - inner.offsetHeight - gap));
            }
            var at = pin ? Math.min(steps.length - 1, Math.floor(progress * steps.length)) : -1;
            return function () {
                bar.style.width = (progress * 100).toFixed(1) + '%';
                steps.forEach(function (s, k) {
                    s.classList.toggle('done', at >= 0 && k <= at);
                    s.classList.toggle('off', at >= 0 && k !== at);
                });
            };
        });
    }

    // The sections below fade up once as they scroll into view, or at once when jumped past.
    var reveals = Array.prototype.slice.call(document.querySelectorAll('.rv'));
    if (reveals.length && !still.matches) {
        root.classList.add('reveal');
        measures.push(function () {
            var shown = reveals.filter(function (el) { return el.getBoundingClientRect().top < window.innerHeight * 0.88; });
            if (!shown.length) return null;
            reveals = reveals.filter(function (el) { return shown.indexOf(el) < 0; });
            return function () { shown.forEach(function (el) { el.classList.add('in'); }); };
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
            var to = { ArrowRight: k + 1, ArrowLeft: k - 1, Home: 0, End: tabs.length - 1 }[e.key];
            if (to === undefined) return;
            e.preventDefault();
            var next = tabs[(to + tabs.length) % tabs.length];
            pick(next);
            next.focus();
        });
    });
    if (tabs.length) pick(tabs[0]);
    // The label says whether the copy worked, then goes back to Copy.
    document.querySelectorAll('.copy').forEach(function (btn) {
        var label = btn.querySelector('.copy-label');
        var say = function (text) {
            label.textContent = text;
            clearTimeout(btn.timer);
            btn.timer = setTimeout(function () { label.textContent = 'Copy'; }, 2000);
        };
        btn.addEventListener('click', function () {
            var text = btn.parentNode.querySelector('.cmd-text').textContent;
            var copy = navigator.clipboard ? navigator.clipboard.writeText(text) : Promise.reject(new Error('no clipboard'));
            copy.then(function () { say('Copied'); }).catch(function () { say('Copy failed'); });
        });
    });

    // Guide pages: the strip scrolls sideways to show the current guide's link.
    var current = document.querySelector('.guide-strip .on');
    if (current) current.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: still.matches ? 'auto' : 'smooth' });

    window.addEventListener('scroll', queue, { passive: true });
    window.addEventListener('resize', queue);
    if (still.addEventListener) still.addEventListener('change', settle);
    settles.forEach(function (fn) { fn(); });
    measure();
})();
