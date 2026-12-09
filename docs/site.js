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
        var span = function (c, s) { return '<span class="' + c + '">' + esc(s) + '</span>'; };
        var dim = function (s) { return span('t-dim', s); };

        // The day before quick add, and the line it types; a line without a
        // time range is stored at now.
        var base = [
            { id: 'backlog', when: '08:00', kind: 'work', text: 'Review backlog', project: 'app' },
            { id: 'commit', when: '09:30', kind: 'commit', text: 'Fix login', project: 'app', git: true },
            { id: 'meeting', when: '10:00-11:00', kind: 'meeting', text: 'Planning', project: '' }
        ];
        var now = '11:40';
        var projects = ['app', 'shop'];
        var placeholder = '@ meeting, ! blocker, > next; HH:MM-HH:MM #project';
        var typed = '! Waiting for VPN access 09:00-09:30 #app';

        // The entry parser: an optional kind prefix, the text, then a time
        // range and a #project in any order.
        var prefixes = { '!': 'blocker', '@': 'meeting', '>': 'next' };
        var clockRE = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;
        var rangeRE = /^[0-9]+:[0-9]+-[0-9]+:[0-9]+$/;
        var parse = function (line) {
            var s = line.trim();
            var e = { kind: 'work', text: '', from: '', to: '', project: '' };
            if (s && prefixes[s[0]]) { e.kind = prefixes[s[0]]; s = s.slice(1); }
            var fields = s.split(/\s+/).filter(Boolean);
            for (; fields.length; fields.pop()) {
                var last = fields[fields.length - 1];
                if (!e.project && last.length > 1 && last[0] === '#' && !/^#[0-9]+$/.test(last)) {
                    e.project = last.slice(1);
                } else if (!e.from && rangeRE.test(last)) {
                    var t = last.split('-');
                    var bad = !clockRE.test(t[0]) || !clockRE.test(t[1]) ? 'use HH:MM-HH:MM, such as 09:00-10:30' :
                        t[0] >= t[1] ? 'the end must be after the start' : '';
                    if (bad) return { error: 'invalid time range "' + last + '": ' + bad };
                    e.from = t[0];
                    e.to = t[1];
                } else {
                    e.text = fields.join(' ');
                    return e;
                }
            }
            return { error: 'entry has no text' };
        };
        var entry = function (e) {
            return { id: 'new', when: e.from ? e.from + '-' + e.to : now, kind: e.kind, text: e.text, project: e.project };
        };
        var added = entry(parse(typed));
        var minutes = function (when) {
            var t = when.split('-').map(function (c) { return +c.slice(0, 2) * 60 + +c.slice(3); });
            return t.length > 1 ? t[1] - t[0] : 0;
        };
        var hours = function (m) {
            var h = Math.floor(m / 60);
            return !h ? (m % 60) + 'm' : m % 60 ? h + 'h' + (m % 60) + 'm' : h + 'h';
        };

        // The quick-add line in segments coloured by what the parser takes them for.
        var segments = function (line) {
            var e = parse(line);
            if (e.error) return [[line, '']];
            var roles = line.split('').map(function () { return ''; });
            if (e.kind !== 'work') roles[line.search(/\S/)] = 'k-' + e.kind + ' b';
            var spans = [];
            line.replace(/\S+/g, function (w, at) { spans.push([at, at + w.length]); });
            spans.slice(spans.length - (e.project ? 1 : 0) - (e.from ? 1 : 0)).forEach(function (sp) {
                for (var k = sp[0]; k < sp[1]; k++) roles[k] = line[sp[0]] === '#' ? 't-amber' : 'k-commit';
            });
            var out = [];
            roles.forEach(function (r, k) {
                if (k && r === roles[k - 1]) out[out.length - 1][0] += line[k];
                else out.push([line[k], r]);
            });
            return out;
        };
        // What the add will store, beside the prefixes and the matching projects.
        var panel = function (line) {
            var e = parse(line);
            var label = function (name) { return (name + '         ').slice(0, 9); };
            var last = line.slice(line.search(/\S*$/));
            var typedProject = last[0] === '#' ? last.slice(1) : null;
            var matches = projects.filter(function (p) { return p.indexOf(typedProject || '') === 0; });
            var completion = typedProject === null ? '' : matches.filter(function (p) { return p !== typedProject; })[0] || '';
            var left = [];
            var head = '';
            if (e.error && !line.trim()) left = [dim('Type an entry: its parse shows here.')];
            else if (e.error) head = '<div>' + label('error') + span('k-blocker', e.error) + '</div>';
            else {
                left = [
                    label('kind') + span('k-' + e.kind, e.kind) + (e.kind !== 'work' ? dim(' from ' + line.trim()[0]) : ''),
                    label('text') + esc(e.text),
                    label('time') + (e.from ? span('k-commit', e.from + '-' + e.to) + dim(' ' + hours(minutes(e.from + '-' + e.to))) : dim('–')),
                    label('project') + (e.project ? span('t-amber', e.project) + (completion ? dim('  tab: ' + completion) : '') : dim('–'))
                ];
            }
            var right = [dim('prefixes'), span('k-meeting', '@') + ' meeting  ' + span('k-blocker', '!') + ' blocker  ' +
                span('k-next', '>') + ' next step', dim('projects'), esc(matches.join('  '))];
            return head + '<div class="parse-cols"><div class="parse-left">' + left.map(function (l) { return '<div>' + l + '</div>'; }).join('') +
                '</div><div class="parse-right">' + right.map(function (l) { return '<div>' + l + '</div>'; }).join('') + '</div></div>';
        };

        // Each step changes the frame before it: the selection, the quick-add
        // line (null while closed), whether the entry was added, the preview.
        var steps = [
            { sel: 0, line: null, added: false, preview: false, note: '', dur: 1600 },
            { key: '↑↓', sel: 1, dur: 1600 },
            { key: '↑↓', sel: 2, dur: 1000 },
            { key: 'i', line: '', dur: 900 }
        ];
        for (var n = 1; n <= typed.length; n++) steps.push({ line: typed.slice(0, n), dur: 60 });
        steps.push({ dur: 1600 });
        steps.push({ key: 'enter', line: null, added: true, flash: true, note: 'Added "Waiting for VPN access"', dur: 1300 });
        steps.push({ key: '↑↓', sel: 1, still: true, dur: 1800 });
        steps.push({ key: 'p', preview: true, dur: 1400 });
        steps.push({ key: '↑↓', sel: 2, dur: 1100 });
        steps.push({ key: '↑↓', sel: 3, dur: 1500 });
        steps.push({ key: 'esc', preview: false, note: '', dur: 1200 });

        // A key that opens or closes a panel first lights up in the hints it was pressed in.
        var frames = [];
        var prev = {};
        steps.forEach(function (s) {
            var next = Object.assign({}, prev, { key: null, flash: false, still: false }, s);
            if (s.key && s.key !== '↑↓') frames.push(Object.assign({}, prev, { key: s.key, flash: false, still: false, dur: 350 }));
            frames.push(next);
            prev = next;
        });
        var stillFrame = frames.findIndex(function (f) { return f.still; });

        var groups = {
            today: [[['←→', 'day'], ['↑↓', 'select']], [['i', 'quick add'], ['a', 'form'], ['e', 'edit'], ['d', 'delete']],
                [['p', 'preview'], ['r', 'run'], ['s', 'status'], ['c', 'settings']], [['?', 'help'], ['q', 'quit']]],
            add: [[['enter', 'add'], ['tab', 'complete'], ['ctrl+f', 'form'], ['esc', 'cancel']]],
            preview: [[['↑↓', 'select'], ['pgup pgdn home end', 'scroll'], ['r', 'run daily'], ['p esc', 'close'], ['q', 'quit']]]
        };
        var rows = byId('t-rows').children;
        var report = byId('t-report').children;
        var fresh = byId('t-new');
        var toggle = byId('demo-toggle');
        var el = {
            crumb: byId('t-crumb'), count: byId('t-count'), sum: byId('t-sum'), box: byId('t-box'), add: byId('t-add'),
            typed: byId('t-typed'), parse: byId('t-parse'), note: byId('t-note'), hints: byId('t-hints')
        };
        var html = function (node, markup) { if (node.innerHTML !== markup) node.innerHTML = markup; };
        var i = 0;
        var timer = 0;
        var playing = false;
        var paused = false;

        var render = function (f) {
            var adding = f.line !== null;
            var events = f.added ? base.concat([added]).sort(function (a, b) { return a.when < b.when ? -1 : a.when > b.when ? 1 : 0; }) : base;
            // The entry being typed shows dimmed at its place by time.
            var list = events.slice();
            var sel = f.sel;
            var pending = null;
            if (adding && !parse(f.line).error) {
                pending = entry(parse(f.line));
                var at = list.findIndex(function (e) { return e.when > pending.when; });
                if (at < 0) at = list.length;
                list.splice(at, 0, pending);
                if (at <= sel) sel++;
            }
            var shown = pending || (f.added ? added : null);
            tui.classList.toggle('preview', f.preview);
            el.crumb.innerHTML = adding ? dim(' › ') + 'Quick add' : f.preview ? dim(' › ') + 'Preview' : '';
            el.count.textContent = events.length;
            var meeting = events.filter(function (e) { return e.kind === 'meeting'; }).reduce(function (m, e) { return m + minutes(e.when); }, 0);
            var blockers = events.filter(function (e) { return e.kind === 'blocker'; }).length;
            html(el.sum, events.length + ' entries' + dim(' · ') + span('k-commit', '●') + ' 1 commit' + dim(' · ') +
                span('k-meeting', '●') + ' ' + hours(meeting) + ' meeting' + (blockers ? dim(' · ') + span('k-blocker', '●') + ' 1 blocker' : ''));
            if (shown) {
                var cells = fresh.children;
                cells[0].textContent = shown.when;
                cells[1].className = 'c-kind k-' + shown.kind;
                cells[1].textContent = '● ' + shown.kind;
                cells[2].textContent = shown.text;
                cells[3].textContent = shown === pending ? 'new' : 'manual';
                cells[4].textContent = shown.project ? '#' + shown.project : '';
            }
            for (var r = 0; r < rows.length; r++) {
                var id = rows[r] === fresh ? 'new' : rows[r].dataset.id;
                var k = list.findIndex(function (e) { return e.id === id; });
                rows[r].hidden = k < 0;
                rows[r].style.order = k;
                rows[r].classList.toggle('sel', k === sel);
                rows[r].classList.toggle('ghost', id === 'new' && !!pending);
                rows[r].classList.toggle('flash', id === 'new' && f.flash);
            }
            var picked = events[f.sel];
            for (var l = 0; l < report.length; l++) report[l].classList.toggle('hl', report[l].dataset.id === picked.id);
            // The selected entry, hidden while quick add or the preview is open.
            el.box.hidden = adding || f.preview;
            html(el.box, '<span class="box-line">' + esc(picked.text) + dim(' · ') + span('k-' + picked.kind, picked.kind) + dim(' · ') +
                esc(picked.when) + (picked.project ? dim(' · ') + span('t-amber', '#' + picked.project) : '') + '</span><span class="box-line">' +
                (picked.git ? dim('Commits come from Git and are read-only.') : 'e' + dim(' edit · ') + 'd' + dim(' delete')) + '</span>');
            el.add.hidden = !adding;
            if (adding) {
                html(el.typed, (f.line ? segments(f.line) : []).map(function (s) { return span(s[1], s[0]); }).join('') +
                    '<span class="cursor"> </span>' + (f.line ? '' : dim(placeholder)));
                html(el.parse, panel(f.line));
            }
            html(el.note, f.note ? '<span class="k-next">✓</span> ' + esc(f.note) : ' ');
            var set = adding ? groups.add : f.preview ? groups.preview : groups.today;
            html(el.hints, set.map(function (g) {
                return g.map(function (h) {
                    var hit = h[0].split(' ').indexOf(f.key) >= 0;
                    return '<span><span class="key' + (hit ? ' hit' : '') + '">' + esc(h[0]) + '</span> ' + h[1] + '</span>';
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

        // The demo scales down to fit its column, its box taking the scaled
        // height; narrower than the smallest scale, on phones, it scrolls.
        var frame = byId('demo-fit');
        var column = frame.parentNode;
        var smallest = 0.55;
        var fitDemo = function () {
            var scale = Math.min(1, column.clientWidth / box.offsetWidth);
            var fits = scale >= smallest;
            column.classList.toggle('fit', fits);
            frame.style.transform = fits ? 'scale(' + scale.toFixed(4) + ')' : '';
            frame.style.marginBottom = fits ? (-box.offsetHeight * (1 - scale)).toFixed(2) + 'px' : '';
        };
        settles.push(fitDemo);
        window.addEventListener('resize', fitDemo);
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
