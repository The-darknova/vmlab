---
title: "vmlab - KVM/QEMU Lab Management CLI"
description: "Single-binary Go CLI for grouping and managing KVM/QEMU libvirt virtual machines configured in virt-manager."
layout: hextra-home
---

<div class="vmlab-page">
  <section class="vmlab-section">
    <div class="vmlab-hero">
      <span class="vmlab-pill">Pure Go &middot; Libvirt RPC &middot; Zero External State</span>
      <h1>
        Group and run your <span class="vmlab-gradient-text">virt-manager</span> labs from one CLI
      </h1>
      <p class="vmlab-lead">
        <code>vmlab</code> organizes KVM/QEMU libvirt virtual machines using native domain XML metadata, keeping full compatibility with <code>virt-manager</code> and <code>virsh</code>.
      </p>
      <div class="vmlab-actions">
        <a class="vmlab-btn vmlab-btn-primary" href="docs/">Get Started</a>
        <a class="vmlab-btn vmlab-btn-secondary" href="docs/commands/">CLI Reference</a>
        <a class="vmlab-btn vmlab-btn-secondary" href="https://github.com/The-darknova/vmlab">View on GitHub</a>
      </div>

      <div class="vmlab-terminal" role="region" aria-label="vmlab terminal workflow example">
        <div class="vmlab-terminal-bar">
          <span class="vmlab-dots" aria-hidden="true">
            <span class="vmlab-dot vmlab-dot-red"></span>
            <span class="vmlab-dot vmlab-dot-amber"></span>
            <span class="vmlab-dot vmlab-dot-green"></span>
          </span>
          <span>vmlab -- qemu:///system</span>
        </div>
        <pre><code><span class="vmlab-prompt">$</span> vmlab group add ncortex ncortex-kali debian13
<span class="vmlab-ok">Added ncortex-kali to group "ncortex".</span>
<span class="vmlab-ok">Added debian13 to group "ncortex".</span>

<span class="vmlab-prompt">$</span> vmlab ls --group ncortex
NAME          STATE     GROUPS   VCPU  MEMORY
debian13      shut off  ncortex  2     4096 MiB
ncortex-kali  running   ncortex  4     8192 MiB

<span class="vmlab-prompt">$</span> vmlab group ls
GROUP    VMS  RUNNING  MEMBERS
ncortex  2    1        debian13,ncortex-kali</code></pre>
      </div>
    </div>
  </section>

  <section class="vmlab-section">
    <div class="vmlab-section-head">
      <h2>Designed for local KVM labs</h2>
      <p>Built as a single static Go binary that speaks directly to libvirt over UNIX domain sockets.</p>
    </div>

    <div class="vmlab-grid">
      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 2L2 7l10 5 10-5-10-5z"/>
            <path d="M2 17l10 5 10-5"/>
            <path d="M2 12l10 5 10-5"/>
          </svg>
        </div>
        <h3>Pure-Go Libvirt RPC</h3>
        <p>Powered by <code>go-libvirt</code> with zero CGO dependencies, no C headers required, and no fragile <code>virsh</code> output scraping.</p>
      </article>

      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="3" width="7" height="7" rx="1"/>
            <rect x="14" y="3" width="7" height="7" rx="1"/>
            <rect x="3" y="14" width="7" height="7" rx="1"/>
            <rect x="14" y="14" width="7" height="7" rx="1"/>
          </svg>
        </div>
        <h3>Native XML Grouping</h3>
        <p>Group memberships live inside each VM's native libvirt <code>&lt;metadata&gt;</code> block, staying attached even across domain edits in <code>virt-manager</code>.</p>
      </article>

      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M4 17l6-6-6-6"/>
            <path d="M12 19h8"/>
          </svg>
        </div>
        <h3>Modular Socket Discovery</h3>
        <p>Automatically discovers both modular <code>virtqemud-sock</code> and monolithic <code>libvirt-sock</code> endpoints with Polkit authentication.</p>
      </article>

      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M9 12l2 2 4-4"/>
            <circle cx="12" cy="12" r="9"/>
          </svg>
        </div>
        <h3>Safe &amp; Idempotent Writes</h3>
        <p>Validates all VM names before any update, leaves unchanged domains untouched, and removes empty metadata blocks on cleanup.</p>
      </article>

      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M16 18l6-6-6-6"/>
            <path d="M8 6l-6 6 6 6"/>
          </svg>
        </div>
        <h3>Scriptable JSON Output</h3>
        <p>Every inventory and group command supports <code>--json</code> alongside human-friendly aligned tables for scripts and automation.</p>
      </article>

      <article class="vmlab-card">
        <div class="vmlab-card-icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 3v18"/>
            <path d="M3 12h18"/>
            <circle cx="12" cy="12" r="9"/>
          </svg>
        </div>
        <h3>Flexible URI Targeting</h3>
        <p>Resolves target hypervisors cleanly via <code>--uri</code>, <code>VMLAB_URI</code>, <code>LIBVIRT_DEFAULT_URI</code>, or <code>qemu:///system</code>.</p>
      </article>
    </div>
  </section>

  <section class="vmlab-section">
    <div class="vmlab-split">
      <div>
        <h2>No sidecar database. Libvirt is the source of truth.</h2>
        <p>
          Instead of maintaining an out-of-band SQLite or YAML inventory that drifts whenever you rename or delete a VM, <code>vmlab</code> writes structured XML directly into libvirt domain metadata under <code>https://vmlab.dev/xmlns/v1</code>.
        </p>
        <ul class="vmlab-checklist">
          <li><span class="vmlab-check-mark" aria-hidden="true">&#10003;</span><span>Zero VM hardware mutations: only domain metadata is touched</span></li>
          <li><span class="vmlab-check-mark" aria-hidden="true">&#10003;</span><span>Works seamlessly for both running and shut-off domains</span></li>
          <li><span class="vmlab-check-mark" aria-hidden="true">&#10003;</span><span>Multi-group membership with deterministic sorted output</span></li>
        </ul>
        <a class="vmlab-btn vmlab-btn-secondary" href="docs/architecture/">Read Architecture Docs</a>
      </div>

      <div class="vmlab-terminal" role="region" aria-label="libvirt domain metadata XML example">
        <div class="vmlab-terminal-bar">
          <span class="vmlab-dots" aria-hidden="true">
            <span class="vmlab-dot vmlab-dot-red"></span>
            <span class="vmlab-dot vmlab-dot-amber"></span>
            <span class="vmlab-dot vmlab-dot-green"></span>
          </span>
          <span>virsh dumpxml debian13 (metadata excerpt)</span>
        </div>
        <pre><code>&lt;domain type='kvm'&gt;
  &lt;name&gt;debian13&lt;/name&gt;
  &lt;metadata&gt;
    <span class="vmlab-prompt">&lt;vmlab:meta xmlns:vmlab="https://vmlab.dev/xmlns/v1"&gt;</span>
      &lt;vmlab:groups&gt;
        &lt;vmlab:group&gt;lab&lt;/vmlab:group&gt;
        &lt;vmlab:group&gt;ncortex&lt;/vmlab:group&gt;
      &lt;/vmlab:groups&gt;
    <span class="vmlab-prompt">&lt;/vmlab:meta&gt;</span>
  &lt;/metadata&gt;
&lt;/domain&gt;</code></pre>
      </div>
    </div>
  </section>

  <section class="vmlab-section">
    <div class="vmlab-section-head">
      <h2>Project Roadmap</h2>
      <p>Built iteratively with unit tests, race checks, and real local KVM/QEMU verification.</p>
    </div>

    <div class="vmlab-roadmap">
      <article class="vmlab-card">
        <span class="vmlab-status-badge">Shipped</span>
        <h3>Phase 1 &amp; Group Metadata</h3>
        <p>Pure-Go libvirt RPC client, modular socket discovery, <code>vmlab ls</code> (with <code>--group</code> and <code>--ungrouped</code>), and <code>vmlab group add/rm/ls</code>.</p>
        <a class="vmlab-card-link" href="docs/commands/">Explore available commands &rarr;</a>
      </article>

      <article class="vmlab-card">
        <span class="vmlab-status-badge">In Progress</span>
        <h3>Group Lifecycle, Metrics &amp; SSH</h3>
        <p>Upcoming Phase 2 capabilities: group <code>start/stop/restart/status</code>, parallel CPU/memory and network probes, and direct <code>vmlab ssh &lt;vm&gt;</code>.</p>
        <a class="vmlab-card-link" href="docs/roadmap/">View full roadmap &rarr;</a>
      </article>
    </div>
  </section>
</div>
