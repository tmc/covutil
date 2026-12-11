// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

const indexTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
	<meta charset="utf-8">
	<title>{{.Title}}</title>
	<style>
		body {
			background: black;
			color: rgb(80, 80, 80);
			font-family: Menlo, monospace;
			font-weight: bold;
			margin: 0;
		}
		#topbar {
			background: black;
			position: sticky;
			top: 0;
			height: 42px;
			border-bottom: 1px solid rgb(80, 80, 80);
			z-index: 10;
			display: flex;
			align-items: center;
			padding: 0 10px;
			gap: 20px;
		}
		#nav { display: flex; align-items: center; gap: 10px; }
		#nav select {
			font-family: Menlo, monospace;
			font-size: 14px;
			background: black;
			color: rgb(200, 200, 200);
			border: 1px solid rgb(80, 80, 80);
			padding: 2px 6px;
		}
		.tab-bar {
			display: flex;
			gap: 4px;
			margin-left: 20px;
		}
		.tab-btn {
			font-family: Menlo, monospace;
			font-size: 13px;
			font-weight: bold;
			background: transparent;
			color: rgb(128, 128, 128);
			border: none;
			border-bottom: 2px solid transparent;
			padding: 10px 12px;
			cursor: pointer;
		}
		.tab-btn:hover { color: rgb(200, 200, 200); }
		.tab-btn.active {
			color: rgb(200, 200, 200);
			border-bottom-color: rgb(128, 200, 128);
		}
		#legend { margin-left: auto; display: flex; gap: 5px; align-items: center; }
		#legend span { margin: 0 5px; }
		#content { padding: 10px; }

		/* Coverage colors — matches go tool cover */
		.cov0 { color: rgb(192, 0, 0); }
		.cov-high { color: rgb(20, 236, 155); }
		.cov-mid { color: rgb(104, 152, 134); }
		.cov-low { color: rgb(192, 0, 0); }
		.cov-none { color: rgb(128, 128, 128); }

		.delta-pos { color: rgb(20, 236, 155); }
		.delta-neg { color: rgb(192, 0, 0); }
		.delta-zero { color: rgb(128, 128, 128); }

		/* Summary stats */
		.summary-line {
			color: rgb(200, 200, 200);
			padding: 4px 0;
		}
		.summary-line .label { color: rgb(128, 128, 128); }
		.summary-line .value { color: rgb(200, 200, 200); }

		/* Filter */
		.filter-bar {
			padding: 8px 0;
			display: flex;
			gap: 10px;
			align-items: center;
		}
		.filter-bar input, .filter-bar button {
			font-family: Menlo, monospace;
			font-size: 13px;
			font-weight: bold;
			background: black;
			color: rgb(200, 200, 200);
			border: 1px solid rgb(80, 80, 80);
			padding: 4px 8px;
		}
		.filter-bar button {
			cursor: pointer;
			border-color: rgb(128, 128, 128);
		}
		.filter-bar button:hover { border-color: rgb(200, 200, 200); }

		/* Package list */
		.pkg-row {
			padding: 2px 0;
			cursor: pointer;
			display: flex;
			justify-content: space-between;
			border-bottom: 1px solid rgb(40, 40, 40);
		}
		.pkg-row:hover { background: rgb(20, 20, 20); }
		.pkg-row.focused, .fn-row.focused {
			outline: 1px solid rgb(128, 200, 128);
			outline-offset: -1px;
		}
		.pkg-name { color: rgb(200, 200, 200); }
		.pkg-cov { min-width: 160px; text-align: right; }

		/* Function list */
		.fn-list { padding-left: 20px; }
		.fn-row {
			padding: 1px 0;
			display: flex;
			justify-content: space-between;
		}
		.fn-name { color: rgb(160, 160, 160); }
		.fn-cov { min-width: 80px; text-align: right; }

		/* Script lines */
		.script-pre {
			background: rgb(10, 10, 10);
			padding: 10px;
			font-size: 13px;
			line-height: 1.6;
			overflow-x: auto;
		}
		.line-num { color: rgb(80, 80, 80); user-select: none; }
		.line-comment { color: rgb(80, 80, 80); }
		.line-command { color: rgb(200, 200, 200); }
		.line-condition { color: rgb(104, 152, 134); }
		.line-file-header { color: rgb(128, 200, 128); }
		.line-blank { color: rgb(40, 40, 40); }
		.line-file-content { color: rgb(160, 160, 160); }
		.cov-badge {
			background: rgb(30, 45, 65);
			color: rgb(160, 200, 240);
			padding: 1px 7px;
			border-radius: 3px;
			font-size: 11px;
			cursor: pointer;
			border: 1px solid rgb(60, 90, 130);
		}
		.cov-badge:hover { background: rgb(40, 60, 90); border-color: rgb(80, 120, 170); }
		.cmd-cov { font-size: 12px; }

		/* Diff summary */
		.diff-summary {
			display: flex;
			gap: 40px;
			padding: 8px 0;
		}
		.diff-stat .label { color: rgb(128, 128, 128); font-size: 12px; }
		.diff-stat .value { color: rgb(200, 200, 200); font-size: 16px; }

		a { color: rgb(128, 200, 128); text-decoration: none; }
		a:hover { text-decoration: underline; }

		.section-header {
			color: rgb(200, 200, 200);
			padding: 12px 0 6px;
			border-bottom: 1px solid rgb(80, 80, 80);
			margin-bottom: 4px;
		}

		.empty-msg { color: rgb(128, 128, 128); padding: 20px 0; }
		.loading-msg { color: rgb(100, 100, 100); padding: 12px 0; font-size: 13px; }
		.error-msg { color: rgb(192, 80, 80); padding: 12px 0; font-size: 13px; }
		.filter-feedback { color: rgb(100, 100, 100); font-size: 12px; padding: 2px 0 6px; }
		#filter { padding-right: 26px; }
		.filter-bar button.filter-clear {
			font-family: Menlo, monospace;
			font-size: 14px;
			background: transparent;
			color: rgb(100, 100, 100);
			border: none;
			cursor: pointer;
			padding: 0 4px;
			margin-left: -28px;
			z-index: 1;
			position: relative;
		}
		.filter-bar button.filter-clear:hover { color: rgb(200, 200, 200); }
		.cmd-detail-block {
			padding: 2px 0 2px 40px;
			font-size: 12px;
			line-height: 1.5;
		}

		/* Tab badges */
		.tab-badge {
			font-size: 10px;
			color: rgb(128, 128, 128);
			margin-left: 3px;
		}
		.tab-btn.disabled { color: rgb(60, 60, 60); cursor: default; }

		/* Script line gutter indicators */
		.line-gutter {
			display: inline-block;
			width: 8px;
			text-align: center;
			color: rgb(60, 60, 60);
			user-select: none;
		}
		.line-gutter.covered { color: rgb(20, 236, 155); }
		.line-gutter.unmeasured { color: rgb(200, 140, 60); }
		.line-gutter.executable { color: rgb(100, 100, 100); }
		.pkg-row.active-script { background: rgb(25, 30, 25); border-left: 2px solid rgb(128, 200, 128); padding-left: 6px; }

		/* Source view */
		.src-view {
			background: rgb(10, 10, 10);
			padding: 8px;
			font-size: 12px;
			line-height: 1.5;
			overflow-x: auto;
			border-left: 2px solid rgb(40, 40, 40);
			margin: 2px 0 4px 20px;
			max-height: 500px;
			overflow-y: auto;
		}
		.src-view .src-line { white-space: pre; }
		.src-view .src-line:hover { background: rgba(255, 255, 255, 0.05); }
		.src-view .src-line.src-clickable { cursor: pointer; }
		.src-view .src-line.attr-open { background: rgba(255, 255, 255, 0.08); }
		.attr-drawer {
			background: rgb(15, 15, 15);
			border-left: 2px solid rgb(80, 80, 80);
			margin: 0 0 2px 10ch;
			padding: 3px 8px;
			font-size: 11px;
			line-height: 1.5;
			color: rgb(160, 160, 160);
			white-space: pre;
		}
		.attr-sole { color: rgb(255, 200, 80); }
		.attr-kind { color: rgb(100, 100, 100); }
		.attr-parent { color: rgb(128, 200, 128); }
		.attr-id { color: rgb(200, 200, 200); }
		.attr-count { color: rgb(128, 180, 128); }
		.attr-empty { color: rgb(100, 100, 100); }
		.src-view .src-num {
			color: rgb(80, 80, 80);
			display: inline-block;
			width: 4ch;
			text-align: right;
			margin-right: 1ch;
			user-select: none;
		}
		.src-view .src-count {
			color: rgb(80, 80, 80);
			display: inline-block;
			width: 5ch;
			text-align: right;
			margin-right: 1ch;
			user-select: none;
			font-size: 11px;
		}
		.src-view .src-count.has-count { color: rgb(128, 180, 128); }
		.src-cov { color: rgb(20, 236, 155); }
		.src-uncov { color: rgb(192, 0, 0); }
		.src-nodata { color: rgb(128, 128, 128); }
		.src-new { color: rgb(80, 200, 255); }
		.src-lost { color: rgb(255, 120, 80); }
		.src-kept { color: rgb(60, 140, 80); }
		.src-kept-uncov { color: rgb(140, 50, 50); }
		.src-view .src-count.diff-changed { color: rgb(200, 200, 200); }

		/* Diff hide-unchanged toggle */
		.diff-toggle {
			font-family: Menlo, monospace;
			font-size: 12px;
			background: transparent;
			color: rgb(128, 128, 128);
			border: 1px solid rgb(80, 80, 80);
			padding: 2px 8px;
			cursor: pointer;
			margin-left: 10px;
		}
		.diff-toggle.active { color: rgb(200, 200, 200); border-color: rgb(128, 200, 128); }
		.diff-hidden-msg { color: rgb(80, 80, 80); padding: 4px 0; font-size: 12px; }
	</style>
</head>
<body>
	<div id="topbar">
		<div id="nav">
			<span style="color:rgb(200,200,200);">{{.Title}}</span>
		</div>
		<div class="tab-bar">
			<button class="tab-btn active" data-tab="coverage" onclick="switchTab('coverage')">coverage</button>
			<button class="tab-btn{{if not .HasBaseline}} disabled{{end}}" data-tab="diff" onclick="{{if .HasBaseline}}switchTab('diff'){{end}}">diff</button>
			<button class="tab-btn{{if not .HasScripts}} disabled{{end}}" data-tab="scripts" onclick="{{if .HasScripts}}switchTab('scripts'){{end}}">scripts{{if .HasScripts}}<span class="tab-badge">({{.ScriptCount}})</span>{{end}}</button>
		</div>
		<div id="legend">
			<span class="cov0">not covered</span>
			<span class="cov-mid">partial</span>
			<span class="cov-high">covered</span>
		</div>
	</div>

	<div id="content">

		<div id="coverage-view" class="tab-content">
			<div class="summary-line">
				<span class="label">packages:</span> <span class="value">{{.Summary.TotalPackages}}</span>
				&nbsp;&nbsp;
				<span class="label">lines:</span> <span class="value">{{.Summary.TotalLines}}</span>
				&nbsp;&nbsp;
				<span class="label">covered:</span> <span class="value">{{.Summary.CoveredLines}}</span>
				&nbsp;&nbsp;
				<span class="label">rate:</span>
				<span class="value {{if lt .Summary.CoverageRate 0.5}}cov-low{{else if lt .Summary.CoverageRate 0.8}}cov-mid{{else}}cov-high{{end}}">{{printf "%.1f" (mult .Summary.CoverageRate 100)}}%</span>
			</div>

			<div class="filter-bar">
				<input type="text" id="filter" placeholder="pattern" size="30" onkeydown="if(event.key==='Enter')loadPackages()"><button class="filter-clear" id="filter-clear" onclick="clearFilter()" title="clear filter" style="display:none">&times;</button>
				<input type="number" id="minCov" placeholder="min%" size="5" step="0.1" min="0" max="100" onkeydown="if(event.key==='Enter')loadPackages()">
				<input type="number" id="maxCov" placeholder="max%" size="5" step="0.1" min="0" max="100" onkeydown="if(event.key==='Enter')loadPackages()">
				<button onclick="loadPackages()">filter</button>
			</div>
			<div class="filter-feedback" id="filter-feedback"></div>

			<div id="packages-list"></div>
		</div>

		<div id="diff-view" class="tab-content" style="display:none">
			<div id="diff-summary-bar"></div>
			<div class="section-header" style="display:flex;justify-content:space-between;align-items:center;">
				<span>package diffs</span>
				<span style="font-size:12px;">
					<button class="diff-toggle active" id="hide-unchanged" onclick="toggleHideUnchanged()">hide unchanged</button>
					sort:
					<button class="tab-btn" id="sort-delta" style="padding:4px 8px;font-size:12px;" onclick="setDiffSort('delta')">|delta|</button>
					<button class="tab-btn" id="sort-name" style="padding:4px 8px;font-size:12px;" onclick="setDiffSort('name')">name</button>
				</span>
			</div>
			<div id="diff-packages-list"></div>
		</div>

		<div id="scripts-view" class="tab-content" style="display:none">
			<div id="scripts-list"></div>
			<div id="script-detail" style="display:none">
				<div class="section-header" id="script-detail-name"></div>
				<div id="script-detail-packages" style="padding:4px 0;"></div>
				<div class="script-pre" id="script-detail-lines"></div>
			</div>
		</div>

	</div>

	<script>
		var totalPackageCount = {{.Summary.TotalPackages}};
		var hasBaseline = {{.HasBaseline}};
		var hasScripts = {{.HasScripts}};
		var fnStartLines = {};

		function isValidTab(name) {
			if (name === 'coverage') return true;
			if (name === 'diff') return hasBaseline;
			if (name === 'scripts') return hasScripts;
			return false;
		}

		function switchTab(name) {
			if (!isValidTab(name)) name = 'coverage';
			document.querySelectorAll('.tab-content').forEach(function(el) { el.style.display = 'none'; });
			document.querySelectorAll('.tab-btn').forEach(function(el) { el.classList.remove('active'); });
			var viewEl = document.getElementById(name + '-view');
			if (viewEl) viewEl.style.display = '';
			var btnEl = document.querySelector('[data-tab="' + name + '"]');
			if (btnEl) btnEl.classList.add('active');
			updateURL();
		}

		function covClass(rate) {
			if (rate >= 0.8) return 'cov-high';
			if (rate >= 0.5) return 'cov-mid';
			return 'cov-low';
		}

		function deltaClass(d) {
			if (d > 0) return 'delta-pos';
			if (d < 0) return 'delta-neg';
			return 'delta-zero';
		}

		function deltaPrefix(d) {
			if (d > 0) return '\u2191';
			if (d < 0) return '\u2193';
			return '\u2192';
		}

		function pct(v) { return (v * 100).toFixed(1) + '%'; }

		function clearFilter() {
			document.getElementById('filter').value = '';
			document.getElementById('filter-clear').style.display = 'none';
			loadPackages();
		}

		function updateFilterClear() {
			var v = document.getElementById('filter').value;
			document.getElementById('filter-clear').style.display = v ? '' : 'none';
		}

		var packagesReqId = 0;

		function loadPackages() {
			var filter = document.getElementById('filter').value;
			var minCov = document.getElementById('minCov').value;
			var maxCov = document.getElementById('maxCov').value;
			var url = '/api/packages?';
			if (filter) url += 'pattern=' + encodeURIComponent(filter) + '&';
			if (minCov !== '') url += 'min_coverage=' + encodeURIComponent(parseFloat(minCov) / 100) + '&';
			if (maxCov !== '') url += 'max_coverage=' + encodeURIComponent(parseFloat(maxCov) / 100) + '&';

			updateFilterClear();
			updateURL();

			var reqId = ++packagesReqId;
			var c = document.getElementById('packages-list');
			c.innerHTML = '<div class="loading-msg">loading...</div>';
			document.getElementById('filter-feedback').textContent = '';

			fetch(url)
				.then(function(r) {
					if (!r.ok) throw new Error('failed to load packages (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(data) {
					if (reqId !== packagesReqId) return;
					if (!data || data.length === 0) {
						c.innerHTML = '<div class="empty-msg">no packages match filter</div>';
						document.getElementById('filter-feedback').textContent = 'showing 0 of ' + totalPackageCount + ' packages';
						return;
					}
					document.getElementById('filter-feedback').textContent = 'showing ' + data.length + ' of ' + totalPackageCount + ' packages';
					var html = '';
					data.forEach(function(pkg, pkgIdx) {
						var id = 'pkg_' + pkgIdx;
						html += '<div class="pkg-row" onclick="togglePkg(\'' + id + '\')">' +
							'<span class="pkg-name">' + escapeHTML(pkg.ImportPath) + '</span>' +
							'<span class="pkg-cov ' + covClass(pkg.CoverageRate) + '">' +
							pct(pkg.CoverageRate) + ' (' + pkg.CoveredLines + '/' + pkg.TotalLines + ')' +
							'</span></div>' +
							'<div class="fn-list" id="fns-' + id + '" style="display:none">';
						if (pkg.Functions && pkg.Functions.length > 0) {
							// Group functions by file so we emit one source div per file.
							var fileIds = {};
							var nextFileIdx = 0;
							var emittedFiles = {};
							pkg.Functions.forEach(function(fn) {
								var srcId = '';
								if (fn.File) {
									if (fileIds[fn.File] === undefined) {
										fileIds[fn.File] = nextFileIdx++;
									}
									srcId = 'src_' + pkgIdx + '_' + fileIds[fn.File];
								}
								var startLine = (fn.Units && fn.Units.length > 0) ? fn.Units[0].StartLine : 0;
								if (startLine > 0) {
									fnStartLines[pkg.ImportPath + '\x00' + fn.Name] = startLine;
								}
								var clickSrc = hasSource && fn.File
									? ' data-file="' + escapeHTML(fn.File) + '" data-src-id="' + srcId + '" data-start-line="' + startLine + '" onclick="toggleSource(this)"'
									: '';
								var cursor = hasSource && fn.File ? 'cursor:pointer;' : '';
								html += '<div class="fn-row" style="' + cursor + '"' + clickSrc + '>' +
									'<span class="fn-name">' + escapeHTML(fn.Name) + '</span>' +
									'<span class="fn-cov ' + covClass(fn.CoverageRate) + '">' + pct(fn.CoverageRate) + '</span>' +
									'</div>';
								if (fn.File && !emittedFiles[fn.File]) {
									html += '<div id="' + srcId + '" style="display:none"></div>';
									emittedFiles[fn.File] = true;
								}
							});
						}
						html += '</div>';
					});
					c.innerHTML = html;
				})
				.catch(function(err) {
					if (reqId !== packagesReqId) return;
					c.innerHTML = '<div class="error-msg">error: ' + escapeHTML(err.message) + '</div>';
				});
		}

		var hasSource = {{.HasSource}};
		var sourceCache = {};
		var attrCache = {};
		var sourceReqId = 0;

		function escapeHTML(s) {
			return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;').replace(/'/g,'&#39;');
		}

		function togglePkg(id) {
			var el = document.getElementById('fns-' + id);
			if (!el) return;
			el.style.display = el.style.display === 'none' ? '' : 'none';
		}

		function toggleSource(rowEl) {
			if (!rowEl) return;
			var file = rowEl.getAttribute('data-file');
			var containerId = rowEl.getAttribute('data-src-id');
			var scrollLine = parseInt(rowEl.getAttribute('data-start-line') || '0', 10);
			var el = document.getElementById(containerId);
			if (!el || !file) return;
			var alreadyHere = el.style.display !== 'none' && rowEl.nextElementSibling === el;
			if (alreadyHere) {
				el.style.display = 'none';
				return;
			}
			rowEl.insertAdjacentElement('afterend', el);
			function scrollToLine() {
				if (scrollLine > 0) {
					var srcView = el.querySelector('.src-view');
					var target = el.querySelector('[data-line="' + scrollLine + '"]');
					if (srcView && target) {
						srcView.scrollTop = Math.max(0, target.offsetTop - srcView.offsetTop - Math.floor(srcView.clientHeight / 3));
					}
				}
			}
			var reqId = ++sourceReqId;
			el.dataset.reqId = String(reqId);
			if (sourceCache[file]) {
				el.innerHTML = renderSource(sourceCache[file]);
				el.style.display = '';
				scrollToLine();
				return;
			}
			el.innerHTML = '<div class="src-view src-nodata">loading...</div>';
			el.style.display = '';
			fetch('/api/source?file=' + encodeURIComponent(file))
				.then(function(r) {
					if (!r.ok) throw new Error('failed to load source (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(data) {
					if (el.dataset.reqId !== String(reqId)) return;
					if (data.error) {
						el.innerHTML = '<div class="src-view src-nodata">' + escapeHTML(data.error) + '</div>';
						return;
					}
					sourceCache[file] = data;
					el.innerHTML = renderSource(data);
					scrollToLine();
				})
				.catch(function(err) {
					if (el.dataset.reqId !== String(reqId)) return;
					el.innerHTML = '<div class="src-view error-msg">' + escapeHTML(err.message) + '</div>';
				});
		}

		function renderSource(data) {
			var lines = data.source.split('\n');
			var blocks = data.blocks || [];
			// Build per-line coverage: max count of any block touching that line.
			// Also track which blocks touch each line for hover info.
			var lineCov = {};
			var lineBlocks = {};
			blocks.forEach(function(b) {
				for (var ln = b.start_line; ln <= b.end_line; ln++) {
					if (lineCov[ln] === undefined || b.count > lineCov[ln]) {
						lineCov[ln] = b.count;
					}
					if (!lineBlocks[ln]) lineBlocks[ln] = [];
					lineBlocks[ln].push(b);
				}
			});
			var html = '<div class="src-view" data-file="' + escapeHTML(data.file || '') + '">';
			lines.forEach(function(line, i) {
				var num = i + 1;
				var escaped = escapeHTML(line);
				var cls = 'src-nodata';
				var countStr = '     ';
				var countCls = 'src-count';
				var title = '';
				var clickable = false;
				if (lineCov[num] !== undefined) {
					cls = lineCov[num] > 0 ? 'src-cov' : 'src-uncov';
					clickable = lineCov[num] > 0;
					countStr = String(lineCov[num]).padStart(5, ' ');
					countCls = 'src-count has-count';
					var blks = lineBlocks[num] || [];
					if (lineCov[num] === 0) {
						title = 'not covered (' + blks.length + ' block' + (blks.length !== 1 ? 's' : '') + ')';
					} else {
						title = lineCov[num] + ' hit' + (lineCov[num] !== 1 ? 's' : '') + ' (' + blks.length + ' block' + (blks.length !== 1 ? 's' : '') + ')';
						if (blks.length > 1) {
							title += ', counts: ' + blks.map(function(b){ return b.count; }).join(', ');
						}
					}
				}
				var titleAttr = title ? ' title="' + escapeHTML(title) + '"' : '';
				var lineCls = clickable ? 'src-line src-clickable' : 'src-line';
				var clickAttr = clickable ? ' onclick="toggleAttrDrawer(this)"' : '';
				html += '<div class="' + lineCls + '" data-line="' + num + '"' + titleAttr + clickAttr + '><span class="src-num">' + num + '</span><span class="' + countCls + '">' + countStr + '</span><span class="' + cls + '">' + escaped + '</span></div>';
			});
			html += '</div>';
			return html;
		}

		function toggleAttrDrawer(lineEl) {
			var next = lineEl.nextElementSibling;
			if (next && next.classList.contains('attr-drawer')) {
				next.remove();
				lineEl.classList.remove('attr-open');
				return;
			}
			var srcView = lineEl.closest('.src-view');
			var file = srcView ? srcView.getAttribute('data-file') : '';
			var line = lineEl.getAttribute('data-line');
			if (!file || !line) return;

			var drawer = document.createElement('div');
			drawer.className = 'attr-drawer';
			drawer.innerHTML = '<span class="attr-empty">loading...</span>';
			lineEl.insertAdjacentElement('afterend', drawer);
			lineEl.classList.add('attr-open');

			var cacheKey = file + ':' + line;
			if (attrCache[cacheKey]) {
				drawer.innerHTML = renderAttrDrawer(attrCache[cacheKey]);
				return;
			}
			fetch('/api/attributors?file=' + encodeURIComponent(file) + '&line=' + encodeURIComponent(line))
				.then(function(r) {
					if (!r.ok) throw new Error('HTTP ' + r.status);
					return r.json();
				})
				.then(function(data) {
					attrCache[cacheKey] = data;
					drawer.innerHTML = renderAttrDrawer(data);
				})
				.catch(function(err) {
					drawer.innerHTML = '<span class="error-msg">error: ' + escapeHTML(err.message) + '</span>';
				});
		}

		function renderAttrDrawer(data) {
			var list = (data && data.attributors) ? data.attributors : [];
			if (list.length === 0) {
				return '<span class="attr-empty">no attributors</span>';
			}
			var html = '';
			if (!data.sole_owner) {
				html += '<div class="attr-kind">attributors (' + list.length + '):</div>';
			}
			list.forEach(function(a) {
				var label = a.display || a.id;
				html += '<div>';
				if (data.sole_owner) {
					html += '<span class="attr-sole">[sole owner]</span> ';
				} else {
					html += '  ';
				}
				html += '<span class="attr-kind">' + escapeHTML(a.kind) + '</span>  ';
				if (a.parent) {
					html += '<span class="attr-parent">' + escapeHTML(a.parent) + '</span>  ';
				}
				html += '<span class="attr-id">' + escapeHTML(label) + '</span>  ' +
					'<span class="attr-count">(' + a.count + 'x)</span></div>';
			});
			return html;
		}

		// Diff
		var diffData = null;
		var diffSort = 'delta';
		var hideUnchanged = true;

		function loadDiff() {
			document.getElementById('diff-summary-bar').innerHTML = '<div class="loading-msg">loading...</div>';
			document.getElementById('diff-packages-list').innerHTML = '';
			fetch('/api/diff?detail=full')
				.then(function(r) {
					if (r.status === 404) {
						document.getElementById('diff-summary-bar').innerHTML =
							'<div class="empty-msg">no baseline configured (use -baseline flag)</div>';
						return null;
					}
					if (!r.ok) throw new Error('failed to load diff (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(data) {
					if (!data) return;
					diffData = data;
					var s = data.summary;
					// Update diff tab badge with delta.
					var diffBtn = document.querySelector('[data-tab="diff"]');
					if (diffBtn) {
						var sign = s.Delta > 0 ? '+' : '';
						diffBtn.innerHTML = 'diff <span class="tab-badge">(' + sign + pct(s.Delta) + ')</span>';
					}
					document.getElementById('diff-summary-bar').innerHTML =
						'<div class="diff-summary">' +
						'<div class="diff-stat"><div class="label">baseline</div><div class="value">' + pct(s.BaselineCoverage) + '</div></div>' +
						'<div class="diff-stat"><div class="label">current</div><div class="value">' + pct(s.CurrentCoverage) + '</div></div>' +
						'<div class="diff-stat"><div class="label">delta</div><div class="value ' + deltaClass(s.Delta) + '">' + (s.Delta > 0 ? '+' : '') + pct(s.Delta) + '</div></div>' +
						'<div class="diff-stat"><div class="label">improved/regressed/unchanged</div><div class="value">' +
						s.PackagesImproved + '/' + s.PackagesRegressed + '/' + s.PackagesUnchanged + '</div></div>' +
						'</div>';
					renderDiffPackages();
				})
				.catch(function(err) {
					document.getElementById('diff-summary-bar').innerHTML = '<div class="error-msg">error: ' + escapeHTML(err.message) + '</div>';
				});
		}

		function setDiffSort(mode) {
			diffSort = mode;
			document.getElementById('sort-delta').classList.toggle('active', mode === 'delta');
			document.getElementById('sort-name').classList.toggle('active', mode === 'name');
			updateURL();
			if (diffData) renderDiffPackages();
		}

		function toggleHideUnchanged() {
			hideUnchanged = !hideUnchanged;
			document.getElementById('hide-unchanged').classList.toggle('active', hideUnchanged);
			updateURL();
			if (diffData) renderDiffPackages();
		}

		function renderDiffPackages() {
			var all = (diffData.packages || []).slice();
			var list = all;
			var hiddenCount = 0;
			if (hideUnchanged) {
				list = all.filter(function(pd) { return Math.abs(pd.Delta) > 1e-9; });
				hiddenCount = all.length - list.length;
			}
			if (diffSort === 'name') {
				list.sort(function(a, b) { return a.ImportPath < b.ImportPath ? -1 : 1; });
			} else {
				list.sort(function(a, b) { return Math.abs(b.Delta) - Math.abs(a.Delta); });
			}
			var c = document.getElementById('diff-packages-list');
			if (list.length === 0 && hiddenCount === 0) {
				c.innerHTML = '<div class="empty-msg">no diffs</div>';
				return;
			}
			var html = '';
			list.forEach(function(pd, pkgIdx) {
				var id = 'diff_' + pkgIdx;
				html += '<div class="pkg-row" onclick="togglePkg(\'' + id + '\')">' +
					'<span class="pkg-name">' + escapeHTML(pd.ImportPath) + '</span>' +
					'<span class="pkg-cov"><span class="' + deltaClass(pd.Delta) + '">' +
					deltaPrefix(pd.Delta) + ' ' + (pd.Delta > 0 ? '+' : '') + pct(pd.Delta) + '</span> ' +
					'<span class="cov-none">' + pct(pd.BaselineRate) + ' &rarr; ' + pct(pd.CurrentRate) + '</span>' +
					'</span></div>' +
					'<div class="fn-list" id="fns-' + id + '" style="display:none">';
				if (pd.Functions && pd.Functions.length > 0) {
					pd.Functions.sort(function(a, b) { return Math.abs(b.Delta) - Math.abs(a.Delta); });
					var fileIds = {};
					var nextFileIdx = 0;
					var emittedFiles = {};
					pd.Functions.forEach(function(fn) {
						var dsrcId = '';
						if (fn.File) {
							if (fileIds[fn.File] === undefined) {
								fileIds[fn.File] = nextFileIdx++;
							}
							dsrcId = 'dsrc_' + pkgIdx + '_' + fileIds[fn.File];
						}
						var clickDSrc = hasSource && fn.File
							? ' data-file="' + escapeHTML(fn.File) + '" data-src-id="' + dsrcId + '" data-pkg="' + escapeHTML(pd.ImportPath) + '" data-fn-name="' + escapeHTML(fn.Name) + '" onclick="toggleDiffSource(this)"'
							: '';
						var cursor = hasSource && fn.File ? 'cursor:pointer;' : '';
						html += '<div class="fn-row" style="' + cursor + '"' + clickDSrc + '>' +
							'<span class="fn-name">' + escapeHTML(fn.Name) + '</span>' +
							'<span class="fn-cov">' +
							'<span class="' + deltaClass(fn.Delta) + '">' + deltaPrefix(fn.Delta) + ' ' + (fn.Delta > 0 ? '+' : '') + pct(fn.Delta) + '</span>' +
							' <span class="cov-none">' + pct(fn.BaselineRate) + ' &rarr; ' + pct(fn.CurrentRate) + '</span>' +
							'</span></div>';
						if (fn.File && !emittedFiles[fn.File]) {
							html += '<div id="' + dsrcId + '" style="display:none"></div>';
							emittedFiles[fn.File] = true;
						}
					});
				} else {
					html += '<div class="fn-row"><span class="fn-name cov-none">no functions</span></div>';
				}
				html += '</div>';
			});
			if (hiddenCount > 0) {
				html += '<div class="diff-hidden-msg">' + hiddenCount + ' unchanged package' + (hiddenCount !== 1 ? 's' : '') + ' hidden</div>';
			}
			c.innerHTML = html;
		}

		var diffSourceCache = {};
		var diffSourceReqId = 0;

		function toggleDiffSource(rowEl) {
			if (!rowEl) return;
			var file = rowEl.getAttribute('data-file');
			var containerId = rowEl.getAttribute('data-src-id');
			var pkg = rowEl.getAttribute('data-pkg') || '';
			var fnName = rowEl.getAttribute('data-fn-name') || '';
			var scrollLine = fnStartLines[pkg + '\x00' + fnName] || 0;
			var el = document.getElementById(containerId);
			if (!el || !file) return;
			var alreadyHere = el.style.display !== 'none' && rowEl.nextElementSibling === el;
			if (alreadyHere) {
				el.style.display = 'none';
				return;
			}
			rowEl.insertAdjacentElement('afterend', el);
			function scrollToLine() {
				if (scrollLine > 0) {
					var srcView = el.querySelector('.src-view');
					var target = el.querySelector('[data-line="' + scrollLine + '"]');
					if (srcView && target) {
						srcView.scrollTop = Math.max(0, target.offsetTop - srcView.offsetTop - Math.floor(srcView.clientHeight / 3));
					}
				}
			}
			var reqId = ++diffSourceReqId;
			el.dataset.reqId = String(reqId);
			if (diffSourceCache[file]) {
				el.innerHTML = renderDiffSource(diffSourceCache[file]);
				el.style.display = '';
				scrollToLine();
				return;
			}
			el.innerHTML = '<div class="src-view src-nodata">loading...</div>';
			el.style.display = '';
			fetch('/api/diff/source?file=' + encodeURIComponent(file))
				.then(function(r) {
					if (!r.ok) throw new Error('failed to load diff source (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(data) {
					if (el.dataset.reqId !== String(reqId)) return;
					if (data.error) {
						el.innerHTML = '<div class="src-view src-nodata">' + escapeHTML(data.error) + '</div>';
						return;
					}
					diffSourceCache[file] = data;
					el.innerHTML = renderDiffSource(data);
					scrollToLine();
				})
				.catch(function(err) {
					if (el.dataset.reqId !== String(reqId)) return;
					el.innerHTML = '<div class="src-view error-msg">' + escapeHTML(err.message) + '</div>';
				});
		}

		function renderDiffSource(data) {
			var lines = data.source.split('\n');
			var baseBlocks = data.baseline_blocks || [];
			var currBlocks = data.current_blocks || [];

			// Build per-line coverage for baseline and current.
			var baseCov = {};
			var currCov = {};
			baseBlocks.forEach(function(b) {
				for (var ln = b.start_line; ln <= b.end_line; ln++) {
					if (baseCov[ln] === undefined || b.count > baseCov[ln]) {
						baseCov[ln] = b.count;
					}
				}
			});
			currBlocks.forEach(function(b) {
				for (var ln = b.start_line; ln <= b.end_line; ln++) {
					if (currCov[ln] === undefined || b.count > currCov[ln]) {
						currCov[ln] = b.count;
					}
				}
			});

			var html = '<div class="src-view">';
			lines.forEach(function(line, i) {
				var num = i + 1;
				var escaped = escapeHTML(line);
				var bv = baseCov[num];
				var cv = currCov[num];
				var hasBase = bv !== undefined;
				var hasCurr = cv !== undefined;
				var cls = 'src-nodata';
				var prefix = ' ';
				var countStr = '     ';
				var countCls = 'src-count';
				var title = '';

				if (hasBase || hasCurr) {
					var b = hasBase ? bv : 0;
					var c = hasCurr ? cv : 0;
					if (b === 0 && c > 0) {
						cls = 'src-new';
						prefix = '+';
						title = 'newly covered: 0\u2192' + c;
					} else if (b > 0 && c === 0) {
						cls = 'src-lost';
						prefix = '-';
						title = 'lost coverage: ' + b + '\u21920';
					} else if (b > 0 && c > 0) {
						cls = 'src-kept';
						prefix = ' ';
						title = 'still covered: ' + b + '\u2192' + c;
					} else {
						cls = 'src-kept-uncov';
						prefix = ' ';
						title = 'still uncovered';
					}
					var changed = b !== c;
					countStr = String(b).padStart(2, ' ') + '\u2192' + String(c).padStart(2, ' ');
					countCls = 'src-count' + (changed ? ' diff-changed' : '');
				}

				var titleAttr = title ? ' title="' + escapeHTML(title) + '"' : '';
				html += '<div class="src-line" data-line="' + num + '"' + titleAttr + '>' +
					'<span class="src-num">' + num + '</span>' +
					'<span class="' + countCls + '">' + countStr + '</span>' +
					'<span class="' + cls + '">' + prefix + ' ' + escaped + '</span></div>';
			});
			html += '</div>';
			return html;
		}

		// Scripts
		var scriptDetailReqId = 0;

		function jumpToPackage(pkg) {
			switchTab('coverage');
			document.getElementById('filter').value = pkg;
			loadPackages();
		}

		function loadScriptsList() {
			var c = document.getElementById('scripts-list');
			c.innerHTML = '<div class="loading-msg">loading...</div>';
			fetch('/api/scripts')
				.then(function(r) {
					if (!r.ok) throw new Error('failed to load scripts (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(list) {
					if (!list || list.length === 0) {
						c.innerHTML = '<div class="empty-msg">no scripts loaded (use -scripts flag)</div>';
						return;
					}
					list.sort(function(a, b) { return a.name < b.name ? -1 : 1; });
					var html = '<div class="section-header">scripts</div>';
					list.forEach(function(s) {
						html += '<div class="pkg-row" data-script="' + escapeHTML(s.name) + '" onclick="loadScriptDetail(this.getAttribute(\'data-script\'))">' +
							'<span class="pkg-name">' + escapeHTML(s.name) + '</span>' +
							'<span class="pkg-cov cov-none">' + s.line_count + ' lines' +
							(s.package_count > 0 ? ', ' + s.package_count + ' pkg' + (s.package_count !== 1 ? 's' : '') : '') +
							'</span></div>';
					});
					c.innerHTML = html;
				})
				.catch(function(err) {
					c.innerHTML = '<div class="error-msg">error: ' + escapeHTML(err.message) + '</div>';
				});
		}

		function loadScriptDetail(name) {
			var reqId = ++scriptDetailReqId;
			document.querySelectorAll('#scripts-list .pkg-row').forEach(function(row) {
				row.classList.toggle('active-script', row.getAttribute('data-script') === name);
			});
			document.getElementById('script-detail-name').textContent = 'script: ' + name + '.txtar';
			document.getElementById('script-detail-packages').innerHTML = '';
			document.getElementById('script-detail-lines').innerHTML = '<span class="loading-msg">loading...</span>';
			document.getElementById('script-detail').style.display = '';
			fetch('/api/scripts?name=' + encodeURIComponent(name))
				.then(function(r) {
					if (!r.ok) throw new Error('failed to load script (HTTP ' + r.status + ')');
					return r.json();
				})
				.then(function(info) {
					if (reqId !== scriptDetailReqId) return;
					document.getElementById('script-detail-name').textContent = 'script: ' + info.name + '.txtar';
					var pkgHtml = '';
					if (info.packages && info.packages.length > 0) {
						pkgHtml = 'covers: ';
						info.packages.forEach(function(p, i) {
							if (i > 0) pkgHtml += ', ';
							pkgHtml += '<a href="#" data-pkg="' + escapeHTML(p) + '" onclick="jumpToPackage(this.getAttribute(\'data-pkg\'));return false;">' + escapeHTML(p) + '</a>';
						});
					} else {
						pkgHtml = '<span class="cov-none">no coverage data (use -script-coverage to link per-script coverage directories)</span>';
					}
					document.getElementById('script-detail-packages').innerHTML = pkgHtml;
					var container = document.getElementById('script-detail-lines');
					var html = '';
					(info.lines || []).forEach(function(ln) {
						var cls = 'line-' + escapeHTML(ln.kind);
						var num = String(ln.number).padStart(4, ' ');
						var text = escapeHTML(ln.text);
						var gutter = '<span class="line-gutter"> </span>';
						if (ln.coverage && ln.coverage.length > 0) {
							gutter = '<span class="line-gutter covered" title="executed with coverage">&#x25cf;</span>';
						} else if (ln.pod_status === 'absent' || ln.pod_status === 'load_error') {
							var exitNote = (ln.exit_code !== undefined && ln.exit_code !== null) ? ' (exit ' + ln.exit_code + ', no coverage pod)' : ' (no coverage pod)';
							gutter = '<span class="line-gutter unmeasured" title="executed' + escapeHTML(exitNote) + '">&#x25cb;</span>';
						} else if (ln.executed) {
							gutter = '<span class="line-gutter executable" title="script statement">&#x00b7;</span>';
						}
						html += '<div style="white-space:pre"><span class="line-num">' + num + '</span> ' + gutter + ' <span class="' + cls + '">' + text + '</span>';
						if (ln.coverage && ln.coverage.length > 0) {
							var badgeId = 'cov_detail_' + ln.number;
							html += '  <span class="cov-badge" onclick="var el=document.getElementById(\'' + badgeId + '\');el.style.display=el.style.display===\'none\'?\'block\':\'none\'">' + ln.coverage.length + ' pkg' + (ln.coverage.length > 1 ? 's' : '') + '</span>';
						}
						html += '</div>';
						if (ln.coverage && ln.coverage.length > 0) {
							var badgeId = 'cov_detail_' + ln.number;
							html += '<div class="cmd-detail-block" id="' + badgeId + '" style="display:none">';
							ln.coverage.forEach(function(c) {
								var rate = (c.coverage_rate * 100).toFixed(1);
								var cls2 = covClass(c.coverage_rate);
								html += '<div><span class="' + cls2 + '">' + rate + '%</span> <a href="#" data-pkg="' + escapeHTML(c.import_path) + '" onclick="jumpToPackage(this.getAttribute(\'data-pkg\'));return false;">' + escapeHTML(c.import_path) + '</a> <span class="cov-none">(' + c.covered_lines + '/' + c.total_lines + ')</span></div>';
							});
							html += '</div>';
						}
					});
					container.innerHTML = html;
				})
				.catch(function(err) {
					if (reqId !== scriptDetailReqId) return;
					document.getElementById('script-detail-lines').innerHTML = '<span class="error-msg">' + escapeHTML(err.message) + '</span>';
				});
		}

		// URL state
		function updateURL() {
			var params = new URLSearchParams();
			var activeTab = document.querySelector('.tab-btn.active');
			var tab = activeTab ? activeTab.getAttribute('data-tab') : 'coverage';
			if (tab !== 'coverage') params.set('tab', tab);
			var filter = document.getElementById('filter').value;
			if (filter) params.set('filter', filter);
			if (tab === 'diff') {
				if (diffSort !== 'delta') params.set('sort', diffSort);
				if (!hideUnchanged) params.set('hide', '0');
			}
			var qs = params.toString();
			var url = window.location.pathname + (qs ? '?' + qs : '');
			history.replaceState(null, '', url);
		}

		function restoreFromURL() {
			var params = new URLSearchParams(window.location.search);
			var tab = params.get('tab');
			var filter = params.get('filter');
			var sort = params.get('sort');
			if (filter) {
				document.getElementById('filter').value = filter;
				updateFilterClear();
			}
			if (sort === 'delta' || sort === 'name') diffSort = sort;
			var hide = params.get('hide');
			if (hide === '1') {
				hideUnchanged = true;
			} else if (hide === '0') {
				hideUnchanged = false;
			}
			document.getElementById('hide-unchanged').classList.toggle('active', hideUnchanged);
			return isValidTab(tab) ? tab : 'coverage';
		}

		// Lazy-load tab data.
		var diffLoaded = false, scriptsLoaded = false;
		var origSwitch = switchTab;
		switchTab = function(name) {
			origSwitch(name);
			if (name === 'diff' && !diffLoaded) { diffLoaded = true; setDiffSort(diffSort); loadDiff(); }
			if (name === 'scripts' && !scriptsLoaded) { scriptsLoaded = true; loadScriptsList(); }
		};

		document.addEventListener('DOMContentLoaded', function() {
			var tab = restoreFromURL();
			loadPackages();
			if (tab !== 'coverage') switchTab(tab);

			document.getElementById('filter').addEventListener('input', updateFilterClear);
		});

		document.addEventListener('keydown', function(e) {
			if ((e.ctrlKey || e.metaKey) && e.key === 'f') {
				e.preventDefault();
				document.getElementById('filter').focus();
				return;
			}

			// Keyboard navigation for package/function rows.
			var ae = document.activeElement;
			var tag = ae ? ae.tagName.toLowerCase() : '';
			if (tag === 'input' || tag === 'textarea' || tag === 'select') return;

			var key = e.key;
			if (key !== 'j' && key !== 'k' && key !== 'ArrowDown' && key !== 'ArrowUp' && key !== 'Enter' && key !== 'Escape') return;

			// Find visible tab content.
			var visibleTab = document.querySelector('.tab-content:not([style*="display: none"]):not([style*="display:none"])');
			if (!visibleTab) return;

			var rows = Array.prototype.slice.call(visibleTab.querySelectorAll('.pkg-row, .fn-row')).filter(function(el) {
				return el.offsetParent !== null;
			});
			if (rows.length === 0) return;

			var focused = visibleTab.querySelector('.pkg-row.focused, .fn-row.focused');
			var idx = focused ? rows.indexOf(focused) : -1;

			if (key === 'j' || key === 'ArrowDown') {
				e.preventDefault();
				var next = idx + 1;
				if (next >= rows.length) next = rows.length - 1;
				if (focused) focused.classList.remove('focused');
				rows[next].classList.add('focused');
				rows[next].scrollIntoView({block: 'nearest'});
			} else if (key === 'k' || key === 'ArrowUp') {
				e.preventDefault();
				var prev = idx - 1;
				if (prev < 0) prev = 0;
				if (focused) focused.classList.remove('focused');
				rows[prev].classList.add('focused');
				rows[prev].scrollIntoView({block: 'nearest'});
			} else if (key === 'Enter' && focused) {
				e.preventDefault();
				focused.click();
			} else if (key === 'Escape' && focused) {
				e.preventDefault();
				// If focused on a fn-row, collapse the parent fn-list.
				if (focused.classList.contains('fn-row')) {
					var fnList = focused.closest('.fn-list');
					if (fnList) fnList.style.display = 'none';
				}
				focused.classList.remove('focused');
			}
		});
	</script>
</body>
</html>`
