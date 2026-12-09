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

    // The link of the section in view, in the nav and in the README's table
    // of contents. The last entry can't scroll up to the nav: at the bottom of
    // the page it is the one in view.
    var follow = function (list, ids, line) {
        var targets = ids.map(byId).filter(Boolean);
        measures.push(function () {
            var active = '';
            targets.forEach(function (s) { if (s.getBoundingClientRect().top <= line) active = s.id; });
            if (targets.length && active && window.innerHeight + window.scrollY >= root.scrollHeight - 2) active = targets[targets.length - 1].id;
            return function () {
                list.forEach(function (a) { a.classList.toggle('on', a.getAttribute('href') === '#' + active); });
            };
        });
    };
    var nav = byId('nav');
    if (nav) follow(nav.querySelectorAll('[data-section]'), ['see', 'readme', 'privacy', 'install'], 140);
    var toc = document.querySelectorAll('.toc a');
    if (toc.length) follow(toc, Array.prototype.map.call(toc, function (a) { return a.getAttribute('href').slice(1); }), 160);

    // TUI pictures: each screen sits in the page or in the screens template;
    // the tiles and the zoom show clones of it.
    var templ = byId('screens');
    var screen = function (name) {
        var found = document.querySelector('.term[data-screen="' + name + '"]:not([aria-hidden])') ||
            (templ && templ.content.querySelector('.term[data-screen="' + name + '"]'));
        return found ? found.cloneNode(true) : null;
    };
    // A clone that only decorates is hidden from assistive technology.
    var quiet = function (term) {
        term.removeAttribute('role');
        term.removeAttribute('aria-label');
        term.setAttribute('aria-hidden', 'true');
        return term;
    };

    // A picture fills the width of its box, scaled down from the terminal's
    // size. Without the script the box scrolls.
    var fitBox = function (box) {
        var term = box.querySelector('.term');
        if (!term) return;
        var scale = Math.min(1, box.clientWidth / term.offsetWidth);
        term.style.transform = 'scale(' + scale.toFixed(4) + ')';
        box.style.height = (term.offsetHeight * scale).toFixed(1) + 'px';
    };
    var boxes = document.querySelectorAll('.fit');
    if (window.ResizeObserver) {
        // A picture's new size can change what fits under the nav: settle again.
        var watch = new ResizeObserver(function (entries) {
            entries.forEach(function (e) { fitBox(e.target); });
            settle();
        });
        boxes.forEach(function (box) { box.classList.add('scaled'); watch.observe(box); });
    }

    // Zoom: a tile opens its picture in a dialog that closes on Close, esc
    // or a click outside the picture.
    var zoom = byId('zoom');
    var zoomFit = byId('zoom-fit');
    var fitZoom = function () {
        var term = zoomFit.firstChild;
        if (!term) return;
        var width = term.offsetWidth;
        var height = term.offsetHeight;
        // The room inside the dialog, less its bar under the picture.
        var css = getComputedStyle(zoom);
        var roomX = zoom.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight);
        var roomY = zoom.clientHeight - parseFloat(css.paddingTop) - parseFloat(css.paddingBottom) -
            byId('zoom-bar').offsetHeight - (parseFloat(css.rowGap) || 0);
        // Never below half size, where the text stops being readable: on a
        // small screen the box scrolls instead.
        var scale = Math.max(0.5, Math.min(1, roomX / width, roomY / height));
        term.style.transform = 'scale(' + scale.toFixed(4) + ')';
        zoomFit.style.width = (width * scale).toFixed(1) + 'px';
        zoomFit.style.height = (height * scale).toFixed(1) + 'px';
    };
    var openZoom = function (tile) {
        var term = screen(tile.dataset.zoom);
        if (!term || !zoom.showModal) return;
        zoomFit.replaceChildren(term);
        byId('zoom-label').textContent = tile.getAttribute('aria-label').replace(/^Zoom: /, '');
        zoom.showModal();
        fitZoom();
        zoomFit.parentNode.scrollTo(0, 0);
    };
    if (zoom) {
        zoom.addEventListener('click', function (e) {
            if (e.target === zoom) zoom.close();
        });
        byId('zoom-close').addEventListener('click', function () { zoom.close(); });
        zoom.addEventListener('close', function () { zoomFit.replaceChildren(); });
        window.addEventListener('resize', fitZoom);
    }

    // Hero: each tile shows its picture; each column repeats its tiles once,
    // hidden from the keyboard, so that its scroll loops without a seam.
    var mosaic = byId('mosaic');
    if (mosaic) {
        mosaic.querySelectorAll('.tile').forEach(function (tile) {
            var term = screen(tile.dataset.zoom);
            if (term) tile.appendChild(quiet(term));
            tile.addEventListener('click', function () { openZoom(tile); });
        });
        // The columns pause while a tile has the keyboard's focus: its column
        // moves to bring it into the middle of the part of the hero in view,
        // and a tile past the side of the screen brings all columns along
        // sideways, again once its column has moved, as the tilt moves it.
        // Both go back when the focus leaves.
        var hero = mosaic.parentNode;
        var shiftBy = 0;
        var shift = function (x) {
            shiftBy = x;
            if (x) mosaic.style.setProperty('--shift', x.toFixed(1) + 'px');
            else mosaic.style.removeProperty('--shift');
        };
        var sideways = function (tile) {
            var shown = hero.getBoundingClientRect();
            var box = mosaic.getBoundingClientRect();
            var left = Math.max(shown.left, box.left) + 16;
            var right = Math.min(shown.right, box.right, root.clientWidth) - 16;
            var at = tile.getBoundingClientRect();
            var side = at.left < left ? left - at.left : at.right > right ? right - at.right : 0;
            if (side) shift(shiftBy + side);
        };
        var bringIn = function (col, tile) {
            hero.scrollTop = 0;
            hero.scrollLeft = 0;
            var shown = hero.getBoundingClientRect();
            var box = mosaic.getBoundingClientRect();
            var top = Math.max(shown.top, box.top, parseFloat(getComputedStyle(root).getPropertyValue('--nav')) || 0);
            var bottom = Math.min(shown.bottom, box.bottom, window.innerHeight);
            var at = tile.getBoundingClientRect();
            var by = (top + bottom) / 2 - (at.top + at.bottom) / 2;
            col.style.top = ((parseFloat(getComputedStyle(col).top) || 0) + by).toFixed(1) + 'px';
            sideways(tile);
        };
        mosaic.querySelectorAll('.col').forEach(function (col) {
            Array.prototype.slice.call(col.children).forEach(function (tile) {
                var copy = tile.cloneNode(true);
                copy.tabIndex = -1;
                copy.setAttribute('aria-hidden', 'true');
                copy.addEventListener('click', function () { openZoom(tile); });
                col.appendChild(copy);
            });
            col.addEventListener('focusin', function (e) { bringIn(col, e.target); });
            col.addEventListener('transitionend', function (e) {
                if (e.target === col && col.contains(document.activeElement)) sideways(document.activeElement);
            });
            col.addEventListener('focusout', function (e) {
                if (!col.contains(e.relatedTarget)) col.style.top = '';
                if (!mosaic.contains(e.relatedTarget)) shift(0);
            });
        });
    }

    // One day: on wide screens tall enough to show it under the nav, it pins
    // there and steps through the day as the page scrolls; a step's button
    // scrolls to it. Elsewhere a step's button shows its picture.
    var how = byId('see');
    if (how) {
        var inner = byId('how-in');
        var bar = byId('how-bar');
        var steps = Array.prototype.slice.call(how.querySelectorAll('.step'));
        var frames = Array.prototype.slice.call(how.querySelectorAll('.frame'));
        var wide = window.matchMedia('(min-width: 900px)');
        var pin = false;
        var top = 0;
        var picked = 0;
        root.classList.add('day-js');
        var span = function () { return Math.max(1, how.offsetHeight - inner.offsetHeight); };
        var fit = function () {
            top = parseFloat(getComputedStyle(root).getPropertyValue('--nav')) || 64;
            pin = false;
            if (wide.matches && !still.matches) {
                how.classList.add('pinned');
                pin = inner.offsetHeight <= window.innerHeight - top;
            }
            how.classList.toggle('pinned', pin);
        };
        settles.push(fit);
        if (wide.addEventListener) wide.addEventListener('change', settle);
        window.addEventListener('resize', fit);
        steps.forEach(function (step, k) {
            step.addEventListener('click', function () {
                if (pin) {
                    var start = how.getBoundingClientRect().top + window.scrollY - top;
                    window.scrollTo({ top: start + span() * (k + 0.5) / steps.length, behavior: still.matches ? 'auto' : 'smooth' });
                } else {
                    picked = k;
                    queue();
                }
            });
        });
        measures.push(function () {
            var at = picked;
            if (pin) {
                var progress = clamp((top - how.getBoundingClientRect().top) / span());
                at = Math.min(steps.length - 1, Math.floor(progress * steps.length));
            }
            return function () {
                bar.style.height = ((at + 1) * 100 / steps.length) + '%';
                steps.forEach(function (s, k) {
                    s.classList.toggle('on', k === at);
                    s.classList.toggle('off', k !== at);
                    if (k === at) s.setAttribute('aria-current', 'step');
                    else s.removeAttribute('aria-current');
                });
                frames.forEach(function (f, k) { f.classList.toggle('on', k === at); });
            };
        });
    }

    // Tabs: each tab list shows the panel of its selected tab; the arrow keys,
    // Home and End move between its tabs.
    document.querySelectorAll('[role="tablist"]').forEach(function (list) {
        var tabs = Array.prototype.slice.call(list.querySelectorAll('[role="tab"]'));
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
        var first = tabs.filter(function (t) { return t.getAttribute('aria-selected') === 'true'; })[0] || tabs[0];
        if (first) pick(first);
    });

    // Copy: the button shows a check and says Copied for a moment, or says
    // that the copy failed.
    document.querySelectorAll('.copy').forEach(function (btn) {
        var label = btn.querySelector('.copy-label');
        var name = btn.getAttribute('aria-label');
        var say = function (text) {
            label.textContent = text;
            btn.classList.toggle('done', text === 'Copied');
            btn.title = text;
            clearTimeout(btn.timer);
            btn.timer = setTimeout(function () {
                label.textContent = '';
                btn.classList.remove('done');
                btn.title = name;
            }, 2000);
        };
        btn.title = name;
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
    // Pinning makes the page taller once the pictures and fonts are in: a
    // link to a section below lands on it again.
    var land = function () {
        settle();
        var target = location.hash && byId(location.hash.slice(1));
        if (target) target.scrollIntoView();
    };
    if (document.fonts) document.fonts.ready.then(land);
    settles.forEach(function (fn) { fn(); });
    measure();
})();
