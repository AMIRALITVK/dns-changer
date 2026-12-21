<script>
  import { onMount, tick } from 'svelte';

  let profiles = [];
  let currentDNS = [];
  let activeIface = '';
  let platform = '';
  let loading = true;
  let selectedId = null;
  let showModal = false;
  let editMode = false;
  let editId = '';
  let formName = '';
  let formServers = [''];
  let formError = '';
  let saving = false;
  let statusMsg = '';
  let statusType = '';
  let undoAvailable = false;
  let statusTimer = null;
  let pinging = {};
  let pingRes = {};
  let pingAllRunning = false;
  let confirmDelete = null;
  let confirmTimer = null;
  let dragId = null;
  let dragOverId = null;
  let busyProfileId = null;
  let search = '';
  let searchEl = null;
  let showBackup = false;
  let backupText = '';
  let backupError = '';

  const APP_VERSION = '1.2.0';
  const dhcpProfile = { id: '__dhcp__', name: 'DHCP (Automatic)', servers: [] };

  const PRESETS = [
    { name: 'Cloudflare', servers: ['1.1.1.1', '1.0.0.1'] },
    { name: 'Google', servers: ['8.8.8.8', '8.8.4.4'] },
    { name: 'Quad9', servers: ['9.9.9.9', '149.112.112.112'] },
    { name: 'AdGuard', servers: ['94.140.14.14', '94.140.15.15'] },
    { name: 'OpenDNS', servers: ['208.67.222.222', '208.67.220.220'] },
  ];

  $: displayProfiles = buildDisplayProfiles(profiles, currentDNS);
  $: selected = displayProfiles.find(p => p.id === selectedId) || null;
  $: hasProfiles = profiles && profiles.length > 0;
  $: q = search.trim().toLowerCase();
  $: visibleProfiles = displayProfiles.filter(p =>
    !q ||
    (p.name && p.name.toLowerCase().includes(q)) ||
    (p.servers || []).some(s => s.toLowerCase().includes(q)) ||
    (p.id === '__dhcp__' && 'dhcp automatic router isp'.includes(q))
  );
  $: dnsActive = selected ? isProfileActive(selected, currentDNS) : false;

  function findMatchingProfile(dns, list) {
    if (!dns || dns.length === 0) return dhcpProfile;
    return (list || []).find(p => sameServers(p.servers, dns)) || null;
  }

  function buildDisplayProfiles(list, dns) {
    const all = list || [];
    const matched = findMatchingProfile(dns, all);
    const custom = dns && dns.length > 0 && !matched
      ? { id: '__custom__', name: 'Custom DNS', servers: [...dns], custom: true }
      : null;
    return custom ? [dhcpProfile, custom, ...all] : [dhcpProfile, ...all];
  }

  function sameServers(a, b) {
    if (!a || !b || a.length === 0 || a.length !== b.length) return false;
    const sa = [...a].sort();
    const sb = [...b].sort();
    return sa.every((v, i) => v === sb[i]);
  }

  function isProfileActive(profile, dns) {
    if (!profile) return false;
    if (profile.id === '__dhcp__') return !dns || dns.length === 0;
    return sameServers(profile.servers, dns);
  }

  function isValidIPv4(s) {
    const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(s);
    return !!m && m.slice(1).every(o => Number(o) <= 255);
  }

  function isTyping(target) {
    if (!target || !target.tagName) return false;
    const tag = target.tagName.toLowerCase();
    return tag === 'input' || tag === 'textarea' || tag === 'select' || target.isContentEditable;
  }

  function focusOnMount(node) {
    node.focus();
    node.select && node.select();
  }

  async function refreshCurrent(force = false) {
    if (!window.go) return;
    if (!force && busyProfileId) return;
    try {
      const dns = await window.go.main.App.GetCurrentDNS();
      currentDNS = dns || [];
    } catch (e) {
      // background refresh — ignore transient errors
    }
  }

  async function load() {
    loading = true;
    try {
      if (!window.go) { setStatus('Backend unavailable', 'error'); return; }
      platform = await window.go.main.App.GetPlatform();
      activeIface = await window.go.main.App.GetActiveInterface();
      currentDNS = await window.go.main.App.GetCurrentDNS();
      profiles = await window.go.main.App.GetProfiles();
      if (currentDNS && currentDNS.length > 0) {
        const matched = profiles.find(p => sameServers(p.servers, currentDNS));
        selectedId = matched ? matched.id : '__custom__';
      } else {
        selectedId = '__dhcp__';
      }
    } catch (e) {
      setStatus('Error: ' + (e.message || e), 'error');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    load();
    const timer = setInterval(() => {
      if (!busyProfileId && !showModal && !showBackup) refreshCurrent();
    }, 5000);
    const onWinFocus = () => {
      if (!busyProfileId && !showModal && !showBackup) refreshCurrent();
    };
    window.addEventListener('focus', onWinFocus);
    return () => {
      clearInterval(timer);
      clearTimeout(statusTimer);
      clearTimeout(confirmTimer);
      window.removeEventListener('focus', onWinFocus);
    };
  });

  function onKeydown(e) {
    if (e.key === 'Escape') {
      if (showBackup) { showBackup = false; return; }
      if (showModal) { showModal = false; return; }
      if (e.target === searchEl) {
        if (search) { search = ''; }
        else { e.target.blur(); }
        return;
      }
      if (!isTyping(e.target)) selectedId = null;
      return;
    }
    if (showModal || showBackup) return;
    if (isTyping(e.target)) return;
    if (e.metaKey || e.ctrlKey || e.altKey) return;

    const key = e.key;
    if (key === '/') {
      e.preventDefault();
      searchEl && searchEl.focus();
    } else if (key === 'n' || key === 'N') {
      e.preventDefault();
      openAdd();
    } else if (key === 'p' || key === 'P') {
      if (selected && selected.id !== '__dhcp__') {
        e.preventDefault();
        pingProfile(selected);
      }
    } else if (key === 'ArrowDown' || key === 'j') {
      e.preventDefault();
      moveSelection(1);
    } else if (key === 'ArrowUp' || key === 'k') {
      e.preventDefault();
      moveSelection(-1);
    } else if (key === 'Enter') {
      const interactive = e.target.closest && e.target.closest('button, [role="button"], a');
      if (!interactive && selected) {
        e.preventDefault();
        applyProfile(selected);
      }
    }
  }

  async function moveSelection(delta) {
    if (!visibleProfiles.length) return;
    const idx = visibleProfiles.findIndex(p => p.id === selectedId);
    const next = idx === -1
      ? (delta > 0 ? 0 : visibleProfiles.length - 1)
      : (idx + delta + visibleProfiles.length) % visibleProfiles.length;
    selectedId = visibleProfiles[next].id;
    await tick();
    const el = document.querySelector('.profile-card.selected');
    el && el.scrollIntoView({ block: 'nearest' });
  }

  function selectProfile(id) {
    selectedId = selectedId === id ? null : id;
    if (selectedId) refreshCurrent();
  }

  async function toggleDNS() {
    if (!selected) { setStatus('Select a profile first', 'warning'); return; }
    if (busyProfileId) return;
    const isDhcp = selected.id === '__dhcp__';
    const wasActive = dnsActive;
    if (wasActive) {
      if (isDhcp) return;
      busyProfileId = selected.id;
      try {
        await window.go.main.App.RemoveDNS();
        currentDNS = [];
        if (selected.id === '__custom__') selectedId = '__dhcp__';
        setStatus('DNS disabled — back to DHCP', 'success');
      } catch (e) {
        setStatus('Remove failed: ' + (e.message || e), 'error');
      } finally {
        busyProfileId = null;
      }
    } else {
      busyProfileId = selected.id;
      try {
        if (isDhcp) {
          await window.go.main.App.RemoveDNS();
          currentDNS = [];
          setStatus('DNS disabled — back to DHCP', 'success');
        } else {
          await window.go.main.App.SetDNS(selected.servers);
          currentDNS = [...selected.servers];
          setStatus('DNS enabled — ' + selected.name, 'success');
        }
      } catch (e) {
        setStatus('Apply failed: ' + (e.message || e), 'error');
      } finally {
        busyProfileId = null;
      }
    }
    await refreshCurrent(true);
  }

  async function applyProfile(profile) {
    if (busyProfileId) return;
    selectedId = profile.id;
    busyProfileId = profile.id;
    const isDhcp = profile.id === '__dhcp__';
    try {
      if (isDhcp) {
        await window.go.main.App.RemoveDNS();
        currentDNS = [];
        setStatus('DNS removed — back to DHCP', 'success');
      } else {
        await window.go.main.App.SetDNS(profile.servers);
        currentDNS = [...profile.servers];
        setStatus('Applied ' + profile.name, 'success');
      }
    } catch (e) {
      setStatus((isDhcp ? 'Remove' : 'Apply') + ' failed: ' + (e.message || e), 'error');
    } finally {
      busyProfileId = null;
    }
    await refreshCurrent(true);
  }

  function openAdd() {
    editMode = false; editId = ''; formName = ''; formServers = [''];
    formError = '';
    showModal = true;
  }

  function saveCustomProfile() {
    editMode = false;
    editId = '';
    formName = '';
    formServers = currentDNS && currentDNS.length ? [...currentDNS] : [''];
    formError = '';
    showModal = true;
  }

  function openEdit(p) {
    editMode = true; editId = p.id; formName = p.name || '';
    formServers = p.servers && p.servers.length ? [...p.servers] : [''];
    formError = '';
    showModal = true;
  }

  function applyPreset(preset) {
    formName = preset.name;
    formServers = [...preset.servers];
    formError = '';
  }

  function addField() { formServers = [...formServers, '']; }

  function remField(i) { formServers = formServers.filter((_, j) => j !== i); }

  function onServerInput(i, e) {
    formServers[i] = e.target.value;
    formServers = formServers;
  }

  async function save() {
    if (saving) return;
    const name = formName.trim();
    if (!name) { formError = 'Name is required'; return; }
    const sv = [...new Set(formServers.map(s => s.trim()).filter(s => s))];
    if (!sv.length) { formError = 'At least one DNS server is required'; return; }
    for (const s of sv) {
      if (!isValidIPv4(s)) { formError = 'Invalid IPv4 address: ' + s; return; }
    }
    const dup = profiles.find(p => p.id !== editId && p.name && p.name.trim().toLowerCase() === name.toLowerCase());
    if (dup) { formError = 'A profile named "' + dup.name + '" already exists'; return; }

    saving = true;
    try {
      if (editMode) {
        await window.go.main.App.UpdateProfile(editId, name, sv);
      } else {
        await window.go.main.App.AddProfile(name, sv);
      }
      showModal = false;
      profiles = await window.go.main.App.GetProfiles();
      setStatus(editMode ? 'Updated "' + name + '"' : 'Added "' + name + '"', 'success');
    } catch (e) {
      formError = 'Save failed: ' + (e.message || e);
    } finally {
      saving = false;
    }
  }

  async function duplicate(p) {
    if (!p) return;
    try {
      let name = p.name + ' copy';
      let n = 2;
      while (profiles.some(x => x.name.toLowerCase() === name.toLowerCase())) {
        name = p.name + ' copy ' + n++;
      }
      await window.go.main.App.AddProfile(name, [...p.servers]);
      profiles = await window.go.main.App.GetProfiles();
      setStatus('Duplicated as "' + name + '"', 'success');
    } catch (e) {
      setStatus('Duplicate failed: ' + (e.message || e), 'error');
    }
  }

  let lastDeleted = null;

  async function del(id) {
    if (confirmDelete !== id) {
      confirmDelete = id;
      clearTimeout(confirmTimer);
      confirmTimer = setTimeout(() => { confirmDelete = null; }, 3000);
      return;
    }
    clearTimeout(confirmTimer);
    confirmDelete = null;
    const p = profiles.find(x => x.id === id);
    try {
      await window.go.main.App.DeleteProfile(id);
      if (selectedId === id) selectedId = null;
      profiles = await window.go.main.App.GetProfiles();
      if (p) {
        lastDeleted = { name: p.name, servers: [...p.servers] };
        setStatus('Deleted "' + p.name + '"', 'success', { undo: true });
      } else {
        setStatus('Deleted', 'success');
      }
    } catch (e) {
      setStatus('Delete failed: ' + (e.message || e), 'error');
    }
  }

  async function undoDelete() {
    if (!lastDeleted) return;
    const d = lastDeleted;
    lastDeleted = null;
    try {
      await window.go.main.App.AddProfile(d.name, d.servers);
      profiles = await window.go.main.App.GetProfiles();
      setStatus('Restored "' + d.name + '"', 'success');
    } catch (e) {
      setStatus('Restore failed: ' + (e.message || e), 'error');
    }
  }

  function handleDragStart(e, profile) {
    if (profile.id === '__dhcp__' || profile.id === '__custom__' || q) return;
    dragId = profile.id;
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', profile.id);
  }

  function handleDragOver(e, profile) {
    if (!dragId || profile.id === '__dhcp__' || profile.id === '__custom__') return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    dragOverId = profile.id;
  }

  function handleDragLeave(profile) {
    if (dragOverId === profile.id) dragOverId = null;
  }

  async function handleDrop(e, profile) {
    e.preventDefault();
    const fromId = dragId;
    const toId = profile.id;
    dragId = null;
    dragOverId = null;
    if (!fromId || fromId === toId || toId === '__dhcp__' || toId === '__custom__') return;
    const arr = [...profiles];
    const from = arr.findIndex(p => p.id === fromId);
    const to = arr.findIndex(p => p.id === toId);
    if (from < 0 || to < 0) return;
    const [moved] = arr.splice(from, 1);
    arr.splice(to, 0, moved);
    profiles = arr;
    try {
      await window.go.main.App.ReorderProfiles(profiles.map(p => p.id));
    } catch (e) {
      setStatus('Reorder failed: ' + (e.message || e), 'error');
    }
  }

  function handleDragEnd() {
    dragId = null;
    dragOverId = null;
  }

  async function ping(server) {
    if (pinging[server]) return pingRes[server] || null;
    pinging[server] = true; pinging = pinging;
    let r;
    try {
      r = await window.go.main.App.PingServer(server);
    } catch (e) {
      r = { server, success: false, latency: 'N/A', error: String(e.message || e) };
    }
    pinging[server] = false; pinging = pinging;
    pingRes[server] = r; pingRes = pingRes;
    return r;
  }

  async function pingProfile(profile) {
    const servers = [...new Set(profile.servers || [])];
    await Promise.all(servers.map(s => ping(s)));
  }

  async function pingAll() {
    if (pingAllRunning || !hasProfiles) return;
    pingAllRunning = true;
    try {
      const servers = [...new Set(profiles.flatMap(p => p.servers || []))];
      await Promise.all(servers.map(s => ping(s)));
    } finally {
      pingAllRunning = false;
    }
  }

  function pingClass(r) {
    if (!r) return '';
    if (!r.success) return 'fail';
    const ms = parseFloat(r.latency);
    if (isNaN(ms)) return 'ok';
    if (ms < 60) return 'fast';
    if (ms < 150) return 'ok';
    return 'slow';
  }

  async function copyText(text) {
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
        return true;
      }
    } catch (e) { /* fall through to legacy copy */ }
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      document.body.removeChild(ta);
      return ok;
    } catch (e) {
      return false;
    }
  }

  async function copyAndToast(text, label) {
    const ok = await copyText(text);
    if (ok) setStatus('Copied ' + label, 'success');
    else setStatus('Copy failed', 'error');
  }

  function openBackup() {
    backupError = '';
    backupText = JSON.stringify(
      (profiles || []).map(p => ({ name: p.name, servers: p.servers })),
      null,
      2
    );
    showBackup = true;
  }

  async function copyBackup() {
    if (!backupText.trim()) { backupError = 'Nothing to copy'; return; }
    const ok = await copyText(backupText);
    if (ok) setStatus('Copied profiles JSON', 'success');
    else backupError = 'Copy failed — select the text and copy manually';
  }

  function parseImport(text) {
    let data;
    try {
      data = JSON.parse(text);
    } catch (e) {
      return { error: 'Invalid JSON' };
    }
    if (!Array.isArray(data)) return { error: 'Expected a JSON array of profiles' };
    const items = [];
    for (const raw of data) {
      const name = raw && typeof raw.name === 'string' ? raw.name.trim() : '';
      const servers = raw && Array.isArray(raw.servers)
        ? [...new Set(raw.servers.map(s => String(s).trim()).filter(Boolean))]
        : [];
      if (!name) return { error: 'Every profile needs a name' };
      if (!servers.length) return { error: '"' + name + '" has no DNS servers' };
      const bad = servers.find(s => !isValidIPv4(s));
      if (bad) return { error: 'Invalid IP "' + bad + '" in "' + name + '"' };
      items.push({ name, servers });
    }
    return { items };
  }

  async function importBackup() {
    backupError = '';
    const res = parseImport(backupText);
    if (res.error) { backupError = res.error; return; }
    if (!res.items.length) { backupError = 'No profiles found in JSON'; return; }
    let added = 0;
    let skipped = 0;
    try {
      for (const item of res.items) {
        const dup = profiles.some(p =>
          p.name.trim().toLowerCase() === item.name.toLowerCase() &&
          sameServers(p.servers, item.servers)
        );
        if (dup) { skipped++; continue; }
        await window.go.main.App.AddProfile(item.name, item.servers);
        added++;
      }
      profiles = await window.go.main.App.GetProfiles();
      showBackup = false;
      let msg = 'Imported ' + added + ' profile' + (added === 1 ? '' : 's');
      if (skipped) msg += ', skipped ' + skipped + ' duplicate' + (skipped === 1 ? '' : 's');
      setStatus(msg, 'success');
    } catch (e) {
      backupError = 'Import failed: ' + (e.message || e);
    }
  }

  function setStatus(msg, type, opts = {}) {
    statusMsg = msg;
    statusType = type;
    undoAvailable = !!opts.undo;
    clearTimeout(statusTimer);
    statusTimer = setTimeout(() => {
      statusMsg = '';
      statusType = '';
      undoAvailable = false;
      lastDeleted = null;
    }, opts.undo ? 6000 : 3500);
  }
</script>

<svelte:window on:keydown={onKeydown} />

<div class="app">
  <header class="header">
    <div class="header-top">
      <div class="brand">
        <div class="logo">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="4"/><line x1="12" y1="2" x2="12" y2="6"/><line x1="12" y1="18" x2="12" y2="22"/><line x1="2" y1="12" x2="6" y2="12"/><line x1="18" y1="12" x2="22" y2="12"/>
          </svg>
        </div>
        <div>
          <h1>DNS Changer</h1>
          <span class="subtitle">{platform}{activeIface ? ' · ' + activeIface : ''}</span>
        </div>
      </div>
    </div>

    <div class="header-actions">
      <div class="header-side">
        {#if selected}
          <div class="selected-info">
            <span class="selected-dot" class:off={!dnsActive}></span>
            {selected.name}
          </div>
          <button
            class="dns-switch"
            class:on={dnsActive}
            role="switch"
            aria-checked={dnsActive}
            aria-label="Toggle DNS for selected profile"
            title={dnsActive ? 'Disable custom DNS (back to DHCP)' : 'Apply selected profile'}
            on:click={toggleDNS}
            disabled={busyProfileId !== null || (selected.id === '__dhcp__' && dnsActive)}
          >
            <span class="knob"></span>
          </button>
          <span class="switch-label" class:on={dnsActive}>{dnsActive ? 'On' : 'Off'}</span>
        {:else}
          <span class="select-hint">Select a profile, then toggle DNS</span>
        {/if}
      </div>

      <div class="header-side right">
        <div class="search-box">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          <input bind:this={searchEl} type="text" bind:value={search} placeholder="Search (/)" aria-label="Search profiles" />
          {#if search}
            <button class="search-clear" aria-label="Clear search" on:click={() => { search = ''; searchEl && searchEl.focus(); }}>
              <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            </button>
          {/if}
        </div>

        <button class="btn btn-ghost" title="Ping all DNS servers" on:click={pingAll} disabled={!hasProfiles || pingAllRunning}>
          {#if pingAllRunning}
            <span class="btn-spinner"></span>
          {:else}
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-4l-3 9L9 3l-3 9H2"/></svg>
          {/if}
          Ping All
        </button>

        <button class="btn btn-ghost" title="Import / Export profiles" on:click={openBackup}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
          Backup
        </button>

        <button class="btn btn-primary" on:click={openAdd} title="New profile (N)">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
          Add Profile
        </button>
      </div>
    </div>
  </header>

  {#if statusMsg}
    <div class="toast toast-{statusType}" role="status">
      <span>{statusMsg}</span>
      {#if undoAvailable && lastDeleted}
        <button class="toast-action" on:click={undoDelete}>Undo</button>
      {/if}
    </div>
  {/if}

  <main class="main">
    {#if loading}
      <div class="loading">
        <div class="spinner"></div>
        <span>Loading...</span>
      </div>
    {:else}
      <div class="profile-list">
        {#each visibleProfiles as profile (profile.id)}
          {@const isDhcp = profile.id === '__dhcp__'}
          {@const isCustom = profile.id === '__custom__'}
          {@const isSelected = profile.id === selectedId}
          {@const isActive = isProfileActive(profile, currentDNS)}
          {@const isPinging = (profile.servers || []).some(s => pinging[s])}
          {@const isBusy = busyProfileId === profile.id}
          <div
            class="profile-card"
            class:dhcp={isDhcp}
            class:custom={isCustom}
            class:selected={isSelected}
            class:dns-active={isActive}
            class:dragging={dragId === profile.id}
            class:drag-over={dragOverId === profile.id && dragId !== profile.id}
            draggable={!isDhcp && !isCustom && !q}
            on:click={() => selectProfile(profile.id)}
            role="button"
            tabindex="0"
            on:keydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), selectProfile(profile.id))}
            on:dragstart={(e) => handleDragStart(e, profile)}
            on:dragover={(e) => handleDragOver(e, profile)}
            on:dragleave={() => handleDragLeave(profile)}
            on:drop={(e) => handleDrop(e, profile)}
            on:dragend={handleDragEnd}
          >
            <div class="card-left">
              {#if !isDhcp && !isCustom && !q}
                <div class="drag-handle" title="Drag to reorder">
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="8" y1="6" x2="16" y2="6"/><line x1="8" y1="12" x2="16" y2="12"/><line x1="8" y1="18" x2="16" y2="18"/></svg>
                </div>
              {/if}
              <div class="radio-circle" class:checked={isSelected}>
                {#if isSelected}
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor"><path d="M20.285 2l-11.285 11.567-5.286-5.011-3.714 3.716 9 8.728 15-15.285z"/></svg>
                {/if}
              </div>
              <div class="card-info">
                <span class="card-name">{profile.name}{#if isCustom}<span class="unsaved-tag">Not saved</span>{/if}</span>
                <div class="card-servers">
                  {#if isDhcp}
                    <span class="dhcp-label">Automatic from router / ISP</span>
                  {:else}
                    {#each profile.servers || [] as server}
                      <button
                        class="server-chip"
                        title={pingRes[server] && !pingRes[server].success ? 'Ping failed: ' + pingRes[server].error : 'Click to copy ' + server}
                        on:click|stopPropagation={() => copyAndToast(server, server)}
                      >
                        <code>{server}</code>
                        {#if pinging[server]}
                          <span class="mini-spinner"></span>
                        {:else if pingRes[server]}
                          <span class="ping-badge {pingClass(pingRes[server])}">
                            {pingRes[server].success ? pingRes[server].latency : '✗'}
                          </span>
                        {/if}
                      </button>
                    {/each}
                  {/if}
                </div>
              </div>
            </div>

            <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
            <div class="card-right" on:click|stopPropagation>
              {#if isBusy}
                <span class="btn-spinner"></span>
              {/if}

              {#if !isDhcp}
                <button class="icon-btn" class:pinging={isPinging} title="Ping servers (P)" aria-label="Ping servers" on:click={() => pingProfile(profile)} disabled={isPinging}>
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M22 12h-4l-3 9L9 3l-3 9H2"/>
                  </svg>
                </button>
                {#if isCustom}
                  <button class="icon-btn" title="Save as profile" aria-label="Save DNS as profile" on:click={saveCustomProfile}>
                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
                      <polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>
                    </svg>
                  </button>
                {:else}
                  <button class="icon-btn" title="Duplicate" aria-label="Duplicate profile" on:click={() => duplicate(profile)}>
                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <rect x="9" y="9" width="13" height="13" rx="2" ry="2"/>
                      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
                    </svg>
                  </button>
                  <button class="icon-btn" title="Edit" aria-label="Edit profile" on:click={() => openEdit(profile)}>
                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
                      <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
                    </svg>
                  </button>
                  <button class="icon-btn danger" title="Delete" aria-label="Delete profile" on:click={() => del(profile.id)}>
                    {#if confirmDelete === profile.id}
                      <span class="confirm-text">Sure?</span>
                    {:else}
                      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                      </svg>
                    {/if}
                  </button>
                {/if}
              {/if}
            </div>
          </div>
        {/each}
      </div>

      {#if q && visibleProfiles.length === 0}
        <div class="empty">
          <p>No profiles match "{search}"</p>
          <button class="btn btn-ghost" on:click={() => { search = ''; searchEl && searchEl.focus(); }}>Clear search</button>
        </div>
      {:else if !hasProfiles}
        <div class="empty">
          <p>No custom profiles yet</p>
          <button class="btn btn-primary" on:click={openAdd}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            Create your first profile
          </button>
        </div>
      {/if}
    {/if}
  </main>

  <footer class="footer">
    <span>v{APP_VERSION}</span>
    <span class="hints">
      <kbd>↑</kbd><kbd>↓</kbd> select · <kbd>Enter</kbd> apply · <kbd>/</kbd> search · <kbd>N</kbd> new · <kbd>P</kbd> ping
    </span>
  </footer>
</div>

{#if showModal}
  <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
  <div class="modal-overlay" role="presentation" on:click={(e) => { if (e.target === e.currentTarget) showModal = false; }}>
    <div class="modal" role="dialog" aria-modal="true">
      <h2>{editMode ? 'Edit Profile' : 'New Profile'}</h2>
      <form on:submit|preventDefault={save}>
        <div class="form-group">
          <label for="prof-name">Name</label>
          <input id="prof-name" type="text" bind:value={formName} placeholder="e.g. Cloudflare" use:focusOnMount />
        </div>

        <div class="form-group">
          <span class="field-label">Quick fill</span>
          <div class="preset-row">
            {#each PRESETS as preset}
              <button type="button" class="preset-chip" on:click={() => applyPreset(preset)}>{preset.name}</button>
            {/each}
          </div>
        </div>

        <div class="form-group">
          <span class="field-label">DNS Servers</span>
          {#each formServers as server, i}
            <div class="server-row">
              <input type="text" value={server} on:input={(e) => onServerInput(i, e)} placeholder="e.g. 1.1.1.1" />
              {#if formServers.length > 1}
                <button type="button" class="icon-btn sm danger" aria-label="Remove server" on:click={() => remField(i)}>
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                </button>
              {/if}
            </div>
          {/each}
          <button type="button" class="btn btn-ghost sm" on:click={addField}>
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            Add Server
          </button>
        </div>

        {#if formError}
          <div class="form-error">{formError}</div>
        {/if}

        <div class="modal-actions">
          <button type="button" class="btn btn-ghost" on:click={() => showModal = false}>Cancel</button>
          <button type="submit" class="btn btn-primary" disabled={saving}>
            {#if saving}<span class="btn-spinner"></span>{/if}
            {editMode ? 'Update' : 'Save'}
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}

{#if showBackup}
  <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
  <div class="modal-overlay" role="presentation" on:click={(e) => { if (e.target === e.currentTarget) showBackup = false; }}>
    <div class="modal wide" role="dialog" aria-modal="true">
      <h2>Import / Export</h2>
      <p class="modal-desc">
        Copy the JSON below to back up your profiles, or paste exported JSON here and click Import.
        Existing exact duplicates are skipped.
      </p>
      <textarea class="backup-textarea" bind:value={backupText} spellcheck="false" rows="11" use:focusOnMount></textarea>
      {#if backupError}
        <div class="form-error">{backupError}</div>
      {/if}
      <div class="modal-actions split">
        <div class="actions-left">
          <button class="btn btn-ghost" on:click={copyBackup}>Copy</button>
          <button class="btn btn-ghost" on:click={() => { backupText = ''; backupError = ''; }}>Clear</button>
        </div>
        <div class="actions-right">
          <button class="btn btn-ghost" on:click={() => showBackup = false}>Close</button>
          <button class="btn btn-primary" on:click={importBackup}>Import</button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .app { display: flex; flex-direction: column; height: 100vh; overflow: hidden; }

  /* ─── Header ─── */
  .header {
    padding: 20px 28px 14px;
    background: rgba(255,255,255,0.03);
    border-bottom: 1px solid var(--border);
    backdrop-filter: blur(20px);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .header-top {
    display: flex;
    align-items: center;
    gap: 24px;
    flex-wrap: wrap;
  }

  .brand { display: flex; align-items: center; gap: 12px; }
  .logo {
    width: 38px; height: 38px;
    border-radius: 10px;
    background: var(--primary-dim);
    color: var(--primary);
    display: flex; align-items: center; justify-content: center;
  }
  .brand h1 { font-size: 17px; font-weight: 700; letter-spacing: -0.3px; line-height: 1.2; }
  .subtitle { font-size: 11px; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.6px; }

  .dns-status {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-left: auto;
  }
  .status-label { font-size: 11px; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.5px; }
  .dns-values { display: flex; gap: 4px; flex-wrap: wrap; }
  .dns-chip {
    padding: 2px 8px; border-radius: 5px;
    background: var(--surface); border: 1px solid var(--border);
    font-size: 12px; font-family: monospace; color: var(--text);
    cursor: pointer; transition: all 0.15s;
  }
  .dns-chip:hover { border-color: var(--primary); color: var(--primary); }
  .dhcp { font-size: 12px; color: var(--text-muted); font-style: italic; padding: 2px 0; }

  /* ─── Header actions ─── */
  .header-actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .header-side { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .header-side.right { gap: 6px; margin-left: auto; flex-wrap: wrap; }

  .selected-info {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    font-weight: 500;
    color: var(--primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .selected-dot {
    width: 6px; height: 6px; border-radius: 50%;
    background: var(--primary);
    animation: pulse-dot 1.8s infinite;
  }
  .selected-dot.off { background: var(--text-muted); animation: none; }
  @keyframes pulse-dot { 0%, 100% { opacity: 1; } 50% { opacity: 0.3; } }
  .select-hint { font-size: 12px; color: var(--text-muted); }

  .dns-switch {
    width: 40px; height: 22px;
    border-radius: 999px;
    background: rgba(255,255,255,0.12);
    border: 1px solid var(--border);
    position: relative;
    cursor: pointer;
    padding: 0;
    flex-shrink: 0;
    transition: background 0.2s, border-color 0.2s;
  }
  .dns-switch .knob {
    position: absolute; top: 2px; left: 2px;
    width: 16px; height: 16px; border-radius: 50%;
    background: #94a3b8;
    transition: transform 0.2s, background 0.2s;
  }
  .dns-switch.on { background: rgba(74,222,128,0.25); border-color: rgba(74,222,128,0.5); }
  .dns-switch.on .knob { transform: translateX(18px); background: var(--success); }
  .dns-switch:disabled { opacity: 0.5; cursor: default; }
  .switch-label { font-size: 11px; font-weight: 700; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.5px; }
  .switch-label.on { color: var(--success); }

  .search-box { position: relative; display: flex; align-items: center; }
  .search-box > svg { position: absolute; left: 9px; color: var(--text-muted); pointer-events: none; }
  .search-box input { width: 150px; padding: 7px 26px 7px 27px; font-size: 12px; }
  .search-clear {
    position: absolute; right: 4px;
    width: 20px; height: 20px; border-radius: 5px;
    border: none; background: transparent;
    color: var(--text-muted); cursor: pointer;
    display: flex; align-items: center; justify-content: center;
  }
  .search-clear:hover { background: var(--surface-hover); color: var(--text); }

  /* ─── Buttons ─── */
  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    padding: 7px 14px;
    border-radius: var(--radius-sm);
    border: none;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s;
    letter-spacing: 0.2px;
    white-space: nowrap;
  }
  .btn:disabled { opacity: 0.45; cursor: not-allowed; }
  .btn-primary { background: var(--primary); color: #000; }
  .btn-primary:hover:not(:disabled) { filter: brightness(1.15); }
  .btn-ghost { background: transparent; color: var(--text); border: 1px solid var(--border); }
  .btn-ghost:hover:not(:disabled) { background: var(--surface-hover); border-color: rgba(255,255,255,0.15); }
  .btn.sm { padding: 5px 10px; font-size: 11px; }

  .btn-spinner, .mini-spinner {
    display: inline-block;
    border-radius: 50%;
    border: 2px solid rgba(255,255,255,0.2);
    border-top-color: currentColor;
    animation: spin 0.7s linear infinite;
  }
  .btn-spinner { width: 12px; height: 12px; }
  .mini-spinner { width: 9px; height: 9px; border-width: 1.5px; color: var(--primary); }

  .icon-btn {
    width: 30px; height: 30px;
    border-radius: 7px;
    border: none;
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
    display: flex; align-items: center; justify-content: center;
    transition: all 0.15s;
  }
  .icon-btn:hover:not(:disabled) { background: var(--surface-hover); color: var(--text); }
  .icon-btn.danger:hover:not(:disabled) { background: rgba(251,113,133,0.12); color: var(--error); }
  .icon-btn:disabled { opacity: 0.3; cursor: not-allowed; }
  .icon-btn.sm { width: 24px; height: 24px; }
  .icon-btn.pinging svg { animation: spin 1s linear infinite; color: var(--primary); }
  .confirm-text { font-size: 10px; font-weight: 700; color: var(--error); }
  .btn-apply { padding: 8px 18px; font-size: 12px; font-weight: 700; min-width: 78px; letter-spacing: 0.3px; }
  .btn-active { background: var(--success); color: #000; }
  .btn-active:hover:not(:disabled) { filter: brightness(1.15); }
  .btn-active:disabled { opacity: 0.6; cursor: default; filter: none; }

  /* ─── Toast ─── */
  .toast {
    position: fixed; top: 16px; right: 16px;
    padding: 10px 16px; border-radius: var(--radius-sm);
    font-size: 13px; font-weight: 500;
    z-index: 100;
    animation: slideIn 0.2s ease;
    box-shadow: 0 8px 30px rgba(0,0,0,0.4);
    backdrop-filter: blur(10px);
    display: flex; align-items: center; gap: 12px;
    max-width: 420px;
  }
  .toast-success { background: rgba(74,222,128,0.15); color: var(--success); border: 1px solid rgba(74,222,128,0.2); }
  .toast-error { background: rgba(251,113,133,0.15); color: var(--error); border: 1px solid rgba(251,113,133,0.2); }
  .toast-warning { background: rgba(251,191,36,0.15); color: var(--warning); border: 1px solid rgba(251,191,36,0.2); }
  .toast-action {
    background: rgba(255,255,255,0.1);
    border: 1px solid rgba(255,255,255,0.15);
    color: inherit;
    font-size: 11px; font-weight: 700;
    padding: 3px 10px; border-radius: 5px; cursor: pointer;
    text-transform: uppercase; letter-spacing: 0.5px;
  }
  .toast-action:hover { background: rgba(255,255,255,0.2); }
  @keyframes slideIn { from { transform: translateX(100%); opacity: 0; } to { transform: translateX(0); opacity: 1; } }

  /* ─── Footer ─── */
  .footer {
    padding: 10px 28px 16px;
    display: flex; align-items: center; justify-content: space-between; gap: 12px;
    font-size: 11px;
    color: var(--text-muted);
    border-top: 1px solid transparent;
  }
  .hints { display: flex; align-items: center; gap: 4px; flex-wrap: wrap; }
  .hints kbd {
    font-family: inherit; font-size: 10px;
    padding: 1px 5px; border-radius: 4px;
    background: var(--surface); border: 1px solid var(--border);
    color: var(--text);
  }

  /* ─── Main ─── */
  .main { flex: 1; overflow-y: auto; min-height: 0; padding: 20px 28px; max-width: 720px; width: 100%; margin: 0 auto; }

  /* ─── Loading ─── */
  .loading {
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    gap: 14px; padding: 80px 0;
    color: var(--text-muted); font-size: 13px;
  }
  .spinner {
    width: 24px; height: 24px; border-radius: 50%;
    border: 2px solid rgba(255,255,255,0.06);
    border-top-color: var(--primary);
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  /* ─── Empty ─── */
  .empty {
    display: flex; flex-direction: column;
    align-items: center; gap: 12px;
    padding: 60px 0;
    color: var(--text-muted);
  }
  .empty p { font-size: 15px; }

  /* ─── Profile List ─── */
  .profile-list { display: flex; flex-direction: column; gap: 8px; }

  .profile-card {
    display: flex; align-items: center; justify-content: space-between;
    padding: 14px 16px;
    border-radius: var(--radius);
    background: var(--surface);
    border: 1px solid var(--border);
    cursor: pointer;
    transition: all 0.15s;
    user-select: none;
  }
  .profile-card:hover { background: var(--surface-hover); }
  .profile-card.selected {
    border-color: var(--primary);
    background: var(--primary-dim);
    box-shadow: 0 0 0 1px rgba(56,189,248,0.3), 0 4px 20px rgba(56,189,248,0.08);
  }
  .profile-card.dns-active {
    border-color: var(--success);
    box-shadow: 0 0 0 1px rgba(74,222,128,0.25), 0 4px 20px rgba(74,222,128,0.06);
  }
  .profile-card.dhcp {
    border-style: dashed;
    border-color: rgba(255,255,255,0.1);
    background: rgba(255,255,255,0.02);
  }
  .profile-card.dhcp:hover { background: rgba(255,255,255,0.05); }
  .profile-card.dhcp.selected {
    border-style: dashed;
    border-color: var(--primary);
    background: var(--primary-dim);
    box-shadow: 0 0 0 1px rgba(56,189,248,0.3), 0 4px 20px rgba(56,189,248,0.08);
  }
  .profile-card.dhcp.dns-active {
    border-style: dashed;
    border-color: var(--success);
    box-shadow: 0 0 0 1px rgba(74,222,128,0.25), 0 4px 20px rgba(74,222,128,0.06);
  }
  .dhcp-label { font-size: 11px; color: var(--text-muted); font-style: italic; }
  .profile-card.custom { border-style: dashed; }
  .unsaved-tag {
    margin-left: 7px;
    font-size: 9px; font-weight: 700;
    padding: 1px 5px; border-radius: 4px;
    background: rgba(251,191,36,0.15); color: var(--warning);
    text-transform: uppercase; letter-spacing: 0.4px;
    vertical-align: middle;
  }

  .card-left { display: flex; align-items: center; gap: 12px; flex: 1; min-width: 0; }

  .radio-circle {
    width: 20px; height: 20px; border-radius: 50%;
    border: 2px solid rgba(255,255,255,0.15);
    display: flex; align-items: center; justify-content: center;
    flex-shrink: 0; transition: all 0.15s;
  }
  .radio-circle.checked {
    border-color: var(--primary);
    background: var(--primary);
    color: #000;
  }
  .profile-card.dns-active .radio-circle.checked { border-color: var(--success); background: var(--success); }

  .card-info { min-width: 0; }
  .card-name { font-size: 14px; font-weight: 600; display: block; margin-bottom: 3px; }
  .card-servers { display: flex; gap: 4px; flex-wrap: wrap; }
  .server-chip {
    display: inline-flex; align-items: center; gap: 5px;
    padding: 1px 6px; border-radius: 5px;
    background: rgba(255,255,255,0.05);
    border: 1px solid transparent;
    cursor: pointer; transition: background 0.15s, border-color 0.15s;
  }
  .server-chip:hover { background: rgba(255,255,255,0.1); border-color: var(--border); }
  .server-chip code {
    padding: 0; background: none;
    font-size: 11px; font-family: monospace;
    color: var(--text-muted);
  }
  .profile-card.selected .server-chip { background: rgba(56,189,248,0.1); }
  .profile-card.selected .server-chip code { color: var(--text); }

  .card-right { display: flex; align-items: center; gap: 3px; flex-shrink: 0; }

  .profile-card.dragging { opacity: 0.4; }
  .profile-card.drag-over { border-top: 2px solid var(--primary); }
  .drag-handle {
    display: flex; align-items: center; cursor: grab;
    color: var(--text-muted); padding: 4px; margin-right: 4px;
    border-radius: 4px; flex-shrink: 0;
  }
  .drag-handle:hover { background: var(--surface-hover); color: var(--text); }
  .profile-card:active .drag-handle { cursor: grabbing; }

  .ping-badge {
    padding: 0 5px; border-radius: 4px;
    font-size: 10px; font-weight: 700; line-height: 16px;
  }
  .ping-badge.fast { color: var(--success); background: rgba(74,222,128,0.12); }
  .ping-badge.ok { color: var(--primary); background: rgba(56,189,248,0.12); }
  .ping-badge.slow { color: var(--warning); background: rgba(251,191,36,0.12); }
  .ping-badge.fail { color: var(--error); background: rgba(251,113,133,0.12); }

  /* ─── Modal ─── */
  .modal-overlay {
    position: fixed; inset: 0;
    background: rgba(0,0,0,0.7);
    display: flex; align-items: center; justify-content: center;
    z-index: 50;
    backdrop-filter: blur(4px);
  }
  .modal {
    background: #14171f;
    border-radius: var(--radius);
    padding: 24px;
    width: 440px; max-width: 90vw;
    max-height: 90vh; overflow-y: auto;
    border: 1px solid var(--border);
    box-shadow: 0 20px 60px rgba(0,0,0,0.6);
  }
  .modal.wide { width: 540px; }
  .modal h2 { font-size: 16px; font-weight: 700; margin-bottom: 20px; }
  .modal-desc { font-size: 12px; color: var(--text-muted); line-height: 1.5; margin: -8px 0 14px; }

  .form-group { margin-bottom: 16px; }
  .form-group label, .field-label {
    display: block; font-size: 11px; color: var(--text-muted);
    margin-bottom: 6px; font-weight: 600; text-transform: uppercase;
    letter-spacing: 0.5px;
  }
  input[type="text"], .backup-textarea {
    width: 100%; padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: rgba(255,255,255,0.04);
    color: var(--text); font-size: 13px;
    outline: none; transition: border-color 0.15s;
  }
  input[type="text"]:focus, .backup-textarea:focus { border-color: var(--primary); }
  .backup-textarea {
    resize: vertical; min-height: 160px;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 12px; line-height: 1.5;
  }

  .preset-row { display: flex; gap: 6px; flex-wrap: wrap; }
  .preset-chip {
    padding: 4px 10px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    font-size: 11px; font-weight: 500;
    cursor: pointer; transition: all 0.15s;
  }
  .preset-chip:hover { border-color: var(--primary); color: var(--primary); background: var(--primary-dim); }

  .form-error {
    font-size: 12px; color: var(--error);
    background: rgba(251,113,133,0.1);
    border: 1px solid rgba(251,113,133,0.2);
    border-radius: var(--radius-sm);
    padding: 7px 10px;
    margin-top: 4px;
  }

  .server-row { display: flex; gap: 8px; margin-bottom: 8px; }
  .server-row input { flex: 1; }

  .modal-actions {
    display: flex; gap: 8px;
    justify-content: flex-end; margin-top: 20px;
  }
  .modal-actions.split { justify-content: space-between; }
  .actions-left, .actions-right { display: flex; gap: 8px; }
</style>
