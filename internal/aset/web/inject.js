/* Disuntikkan ke SETIAP halaman (sebelum skrip halaman berjalan).
 * - Menyediakan window.ExamBro untuk web ujian.
 * - Menampilkan bilah kecil (jam, baterai, muat ulang, keluar) di halaman ujian.
 * - Menampilkan layar kunci saat pelanggaran melewati batas.
 * Nilai {{...}} diisi aplikasi sebagai string JSON. */
(() => {
  'use strict';
  if (window.top !== window || window.__exambroSiap) return;
  Object.defineProperty(window, '__exambroSiap', { value: true });

  const BASIS = {{BASIS}};
  const VERSI = {{VERSI}};
  const PLATFORM = {{PLATFORM}};
  const NAMA = {{NAMA}};

  const kirim = (o) => {
    const s = JSON.stringify(o);
    try {
      if (window.chrome && window.chrome.webview) window.chrome.webview.postMessage(s);
      else if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.exambro)
        window.webkit.messageHandlers.exambro.postMessage(s);
    } catch (e) { /* abaikan */ }
  };

  const pendengar = [];
  Object.defineProperty(window, '__exambroTerima', {
    value: (o) => { for (const f of pendengar) { try { f(o); } catch (e) { console.error(e); } } },
  });

  Object.defineProperty(window, 'ExamBro', {
    value: Object.freeze({
      versi: VERSI,
      platform: PLATFORM,
      nama: NAMA,
      kirim,
      dengar: (f) => { if (typeof f === 'function') pendengar.push(f); },
      /** Tutup aplikasi (tanpa sandi bila diizinkan pengawas, misal setelah siswa menekan Selesai). */
      keluar: () => kirim({ aksi: 'keluar_web' }),
      muatUlang: () => location.reload(),
    }),
  });

  // Cetak / simpan sebagai PDF membuka dialog sistem → dimatikan.
  try { window.print = () => {}; } catch (e) { /* abaikan */ }

  const lokal = location.origin === BASIS;
  if (lokal && (location.pathname === '/' || location.pathname === '/beranda.html')) return; // beranda punya UI sendiri

  // ----------------------------------------------------------------- UI
  const ikon = {
    muat: '<svg viewBox="0 0 24 24"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 5v6h-6"/></svg>',
    rumah: '<svg viewBox="0 0 24 24"><path d="M3 11l9-7 9 7M5 10v10h5v-6h4v6h5V10"/></svg>',
    keluar: '<svg viewBox="0 0 24 24"><path d="M12 3v9M6.3 6.3a8 8 0 1 0 11.4 0"/></svg>',
    gembok: '<svg viewBox="0 0 24 24"><rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg>',
    geser: '<svg viewBox="0 0 24 24"><circle cx="9" cy="6" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="18" r="1"/></svg>',
  };

  const css = `
  :host{all:initial}
  *{box-sizing:border-box;font-family:"Segoe UI",system-ui,-apple-system,sans-serif}
  svg{width:18px;height:18px;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
  .bilah{position:fixed;right:16px;bottom:16px;z-index:2147483646;display:flex;align-items:center;gap:2px;
    background:rgba(15,23,42,.92);color:#e2e8f0;border-radius:999px;padding:4px 6px 4px 4px;
    box-shadow:0 6px 24px rgba(0,0,0,.28);font-size:13px;user-select:none;opacity:.55;transition:opacity .2s}
  .bilah:hover,.bilah.tetap{opacity:1}
  .pegangan{cursor:grab;color:#64748b;display:flex;padding:4px 2px}
  .pegangan svg{width:14px;height:14px;fill:currentColor;stroke:none}
  .info{display:flex;align-items:center;gap:8px;padding:0 8px;font-variant-numeric:tabular-nums;white-space:nowrap}
  .titik{width:8px;height:8px;border-radius:50%;background:#22c55e;box-shadow:0 0 0 3px rgba(34,197,94,.2)}
  .titik.mati{background:#ef4444;box-shadow:0 0 0 3px rgba(239,68,68,.25)}
  .langgar{background:#b45309;color:#fff;border-radius:999px;padding:1px 8px;font-size:12px;display:none}
  .langgar.ada{display:inline-block}
  button{all:unset;cursor:pointer;display:flex;align-items:center;justify-content:center;width:32px;height:32px;border-radius:50%;color:#cbd5e1}
  button:hover{background:rgba(255,255,255,.12);color:#fff}
  button.merah:hover{background:#dc2626;color:#fff}
  .toast{position:fixed;left:50%;top:18px;transform:translateX(-50%);z-index:2147483647;display:flex;flex-direction:column;gap:8px;align-items:center;pointer-events:none}
  .toast div{background:#0f172a;color:#f8fafc;padding:10px 18px;border-radius:10px;font-size:14px;box-shadow:0 8px 30px rgba(0,0,0,.3);max-width:80vw;animation:muncul .2s ease-out}
  .toast div.bahaya{background:#b91c1c}.toast div.waspada{background:#b45309}.toast div.sukses{background:#15803d}
  @keyframes muncul{from{opacity:0;transform:translateY(-6px)}to{opacity:1;transform:none}}
  .layar{position:fixed;inset:0;z-index:2147483647;display:none;align-items:center;justify-content:center;background:rgba(2,6,23,.72);backdrop-filter:blur(6px)}
  .layar.buka{display:flex}
  .layar.kunci{background:#0b1220}
  .kamera{position:fixed;left:16px;bottom:16px;z-index:2147483646;width:176px;border-radius:12px;overflow:hidden;background:#0b1a2d;
    box-shadow:0 8px 28px rgba(0,0,0,.35);border:2px solid #c9972b;display:none}
  .kamera.buka{display:block}
  .kamera video{display:block;width:100%;aspect-ratio:4/3;object-fit:cover;transform:scaleX(-1);background:#0b1a2d}
  .kamera .lbl{position:absolute;left:6px;top:6px;font-size:10.5px;letter-spacing:1px;background:rgba(0,0,0,.6);color:#fff;padding:2px 7px;border-radius:4px;font-weight:600}
  .kamera .lbl::before{content:"";display:inline-block;width:7px;height:7px;border-radius:50%;background:#e5484d;margin-right:5px;vertical-align:0;animation:kedip 1.6s infinite}
  @keyframes kedip{50%{opacity:.25}}
  .kamera .ket{display:none;position:absolute;inset:0;align-items:center;justify-content:center;text-align:center;padding:10px;font-size:12px;line-height:1.4;color:#fff;background:rgba(179,38,30,.88)}
  .kamera.mati{border-color:#b3261e}.kamera.mati .ket{display:flex}
  .kartu{width:min(420px,92vw);background:#fff;color:#0f172a;border-radius:16px;padding:28px;box-shadow:0 30px 80px rgba(0,0,0,.4);text-align:center}
  .kartu .simbol{width:56px;height:56px;margin:0 auto 12px;border-radius:50%;display:flex;align-items:center;justify-content:center;background:#fee2e2;color:#b91c1c}
  .kartu .simbol svg{width:28px;height:28px}
  .kartu h2{margin:0 0 6px;font-size:20px}
  .kartu p{margin:0 0 18px;color:#475569;font-size:14px;line-height:1.5}
  .kartu input{width:100%;padding:12px 14px;border:1.5px solid #cbd5e1;border-radius:10px;font-size:15px;outline:none;margin-bottom:10px}
  .kartu input:focus{border-color:#2563eb;box-shadow:0 0 0 3px rgba(37,99,235,.15)}
  .kartu .galat{color:#b91c1c;font-size:13px;min-height:18px;margin-bottom:8px}
  .kartu .aksi{display:flex;gap:10px}
  .kartu .aksi button{flex:1;width:auto;height:44px;border-radius:10px;font-weight:600;font-size:14px}
  .kartu .aksi .utama{background:#dc2626;color:#fff}.kartu .aksi .utama:hover{background:#b91c1c}
  .kartu .aksi .biru{background:#2563eb;color:#fff}.kartu .aksi .biru:hover{background:#1d4ed8}
  .kartu .aksi .kedua{background:#f1f5f9;color:#0f172a}.kartu .aksi .kedua:hover{background:#e2e8f0}
  `;

  let host, akar, elJam, elTitik, elBaterai, elLanggar, elToast, layarKeluar, layarKunci;

  const pasang = () => {
    if (host && host.isConnected) return;
    host = document.createElement('exambro-bilah');
    akar = host.attachShadow({ mode: 'closed' });
    // adoptedStyleSheets tidak terkena CSP style-src halaman ujian.
    let gaya = '';
    try { const ss = new CSSStyleSheet(); ss.replaceSync(css); akar.adoptedStyleSheets = [ss]; }
    catch (e) { gaya = `<style>${css}</style>`; }
    akar.innerHTML = `${gaya}
      <div class="toast"></div>
      <div class="bilah" part="bilah">
        <span class="pegangan" title="Geser">${ikon.geser}</span>
        <span class="info"><span class="titik" title="Koneksi"></span><span class="jam">--:--:--</span>
          <span class="baterai"></span><span class="langgar" title="Pelanggaran"></span></span>
        <button class="b-muat" title="Muat ulang halaman">${ikon.muat}</button>
        <button class="b-rumah" title="Halaman awal ujian">${ikon.rumah}</button>
        <button class="b-keluar merah" title="Keluar dari ujian">${ikon.keluar}</button>
      </div>
      <div class="kamera" part="kamera"><video autoplay muted playsinline></video><span class="lbl">WEBCAM</span><span class="ket"></span></div>
      <div class="layar l-keluar"><div class="kartu">
        <div class="simbol">${ikon.keluar}</div>
        <h2>Keluar dari ujian</h2>
        <p>Masukkan sandi keluar ujian untuk menutup aplikasi.</p>
        <input type="password" class="i-keluar" placeholder="Sandi keluar ujian" autocomplete="off">
        <div class="galat g-keluar"></div>
        <div class="aksi"><button class="kedua t-batal">Batal</button><button class="utama t-keluar">Keluar</button></div>
      </div></div>
      <div class="layar l-rumah"><div class="kartu">
        <div class="simbol">${ikon.rumah}</div>
        <h2>Kembali ke halaman awal ujian?</h2>
        <p>Halaman ini akan ditinggalkan. Pastikan jawaban sudah tersimpan sebelum melanjutkan.</p>
        <div class="aksi"><button class="kedua t-rumah-batal">Batal</button><button class="biru t-rumah">Ya, kembali</button></div>
      </div></div>
      <div class="layar kunci l-kunci"><div class="kartu">
        <div class="simbol">${ikon.gembok}</div>
        <h2>Ujian dikunci</h2>
        <p class="p-kunci">Terlalu banyak pelanggaran. Panggil pengawas untuk membuka.</p>
        <input type="password" class="i-kunci" placeholder="Sandi keluar ujian" autocomplete="off">
        <div class="galat g-kunci"></div>
        <div class="aksi"><button class="biru t-buka">Buka kunci</button></div>
      </div></div>`;
    (document.documentElement || document).appendChild(host);

    const q = (s) => akar.querySelector(s);
    elJam = q('.jam'); elTitik = q('.titik'); elBaterai = q('.baterai'); elLanggar = q('.langgar');
    elToast = q('.toast'); layarKeluar = q('.l-keluar'); layarKunci = q('.l-kunci');

    q('.b-muat').onclick = () => location.reload();
    const layarRumah = q('.l-rumah');
    q('.b-rumah').onclick = () => { layarRumah.classList.add('buka'); setTimeout(() => q('.t-rumah-batal').focus(), 30); };
    q('.t-rumah-batal').onclick = () => layarRumah.classList.remove('buka');
    q('.t-rumah').onclick = () => { layarRumah.classList.remove('buka'); kirim({ aksi: 'beranda_ujian' }); };
    layarRumah.onkeydown = (e) => { if (e.key === 'Escape') layarRumah.classList.remove('buka'); };
    q('.b-keluar').onclick = () => bukaKeluar();
    q('.t-batal').onclick = () => layarKeluar.classList.remove('buka');
    const keluar = () => { kirim({ aksi: 'keluar', sandi: q('.i-keluar').value }); q('.i-keluar').value = ''; };
    q('.t-keluar').onclick = keluar;
    q('.i-keluar').onkeydown = (e) => { if (e.key === 'Enter') keluar(); if (e.key === 'Escape') layarKeluar.classList.remove('buka'); };
    const buka = () => { kirim({ aksi: 'buka_kunci', sandi: q('.i-kunci').value }); q('.i-kunci').value = ''; };
    q('.t-buka').onclick = buka;
    q('.i-kunci').onkeydown = (e) => { if (e.key === 'Enter') buka(); };

    // geser bilah
    const bilah = q('.bilah');
    const pegangan = q('.pegangan');
    pegangan.onpointerdown = (e) => {
      e.preventDefault();
      pegangan.setPointerCapture(e.pointerId);
      const r = bilah.getBoundingClientRect();
      const dx = e.clientX - r.left, dy = e.clientY - r.top;
      bilah.classList.add('tetap');
      pegangan.onpointermove = (m) => {
        const x = Math.max(4, Math.min(innerWidth - r.width - 4, m.clientX - dx));
        const y = Math.max(4, Math.min(innerHeight - r.height - 4, m.clientY - dy));
        Object.assign(bilah.style, { left: x + 'px', top: y + 'px', right: 'auto', bottom: 'auto' });
      };
      pegangan.onpointerup = () => { pegangan.onpointermove = null; bilah.classList.remove('tetap'); };
    };
  };

  const bukaKeluar = (pesan) => {
    pasang();
    layarKeluar.classList.add('buka');
    akar.querySelector('.g-keluar').textContent = pesan || '';
    setTimeout(() => akar.querySelector('.i-keluar').focus(), 30);
  };

  const toast = (pesan, tipe) => {
    pasang();
    const d = document.createElement('div');
    d.className = tipe || '';
    d.textContent = pesan;
    elToast.appendChild(d);
    setTimeout(() => d.remove(), tipe === 'bahaya' ? 6000 : 3500);
  };

  const aturLanggar = (jumlah, maks) => {
    if (!elLanggar) return;
    elLanggar.classList.toggle('ada', jumlah > 0);
    elLanggar.textContent = maks > 0 ? `⚠ ${jumlah}/${maks}` : `⚠ ${jumlah}`;
  };

  const kunci = (pesan) => {
    pasang();
    layarKeluar.classList.remove('buka');
    if (pesan) akar.querySelector('.p-kunci').textContent = pesan;
    layarKunci.classList.add('buka');
    setTimeout(() => akar.querySelector('.i-kunci').focus(), 30);
  };

  // ----------------------------------------------------------------- webcam (pengawasan)
  let kamMulai = false, kamLapor = false, kamUlang = null;
  const mulaiKamera = () => {
    if (kamMulai) return;
    kamMulai = true;
    pasang();
    const kotak = akar.querySelector('.kamera');
    const video = kotak.querySelector('video');
    const ket = kotak.querySelector('.ket');
    kotak.classList.add('buka');
    let gelap = 0;
    const kanvas = document.createElement('canvas');
    kanvas.width = 32; kanvas.height = 24;
    const ctx = kanvas.getContext('2d', { willReadFrequently: true });

    const masalah = (detail, lapor) => {
      kotak.classList.add('mati');
      ket.textContent = detail;
      if (lapor && !kamLapor) { kamLapor = true; kirim({ aksi: 'kamera', status: 'mati', detail }); }
      clearTimeout(kamUlang);
      kamUlang = setTimeout(buka, 5000);
    };
    const pulih = () => { kotak.classList.remove('mati'); kamLapor = false; gelap = 0; };

    const buka = async () => {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        // Halaman http:// yang tidak terdaftar sebagai server → bukan salah siswa.
        kotak.classList.add('mati');
        ket.textContent = 'Webcam tidak tersedia di alamat ini';
        kirim({ aksi: 'kamera', status: 'tidak_didukung', detail: location.origin });
        return;
      }
      try {
        const s = await navigator.mediaDevices.getUserMedia({ video: { width: { ideal: 320 }, height: { ideal: 240 } }, audio: false });
        video.srcObject = s;
        pulih();
        s.getVideoTracks().forEach((t) => { t.onended = () => masalah('Webcam terputus', true); });
      } catch (e) {
        masalah({ NotFoundError: 'Webcam tidak ditemukan', NotAllowedError: 'Akses webcam ditolak', NotReadableError: 'Webcam dipakai aplikasi lain' }[e.name] || 'Webcam gagal dibuka', true);
      }
    };
    // Lensa ditutup → gambar hitam pekat selama ±15 detik.
    setInterval(() => {
      if (kotak.classList.contains('mati') || video.readyState < 2) return;
      try {
        ctx.drawImage(video, 0, 0, 32, 24);
        const d = ctx.getImageData(0, 0, 32, 24).data;
        let jumlah = 0;
        for (let i = 0; i < d.length; i += 4) jumlah += d[i] + d[i + 1] + d[i + 2];
        const terang = jumlah / (d.length / 4) / 3;
        gelap = terang < 10 ? gelap + 1 : 0;
        if (gelap >= 3 && !kamLapor) { kamLapor = true; kirim({ aksi: 'kamera', status: 'mati', detail: 'Lensa webcam tertutup' }); }
        if (gelap === 0) kamLapor = false;
      } catch (e) { /* abaikan */ }
    }, 5000);
    buka();
  };

  pendengar.push((o) => {
    switch (o.jenis) {
      case 'status':
        if (o.webcam) mulaiKamera();
        aturLanggar(o.pelanggaran, o.maks);
        if (o.terkunci) kunci(o.pesan_kunci);
        else if (layarKunci) layarKunci.classList.remove('buka');
        break;
      case 'toast': toast(o.pesan, o.tipe); break;
      case 'pelanggaran':
        aturLanggar(o.jumlah, o.maks);
        toast(o.pesan, 'bahaya');
        window.dispatchEvent(new CustomEvent('exambro:pelanggaran', { detail: { jenis: o.jenis_pelanggaran, jumlah: o.jumlah, maks: o.maks, pesan: o.pesan } }));
        break;
      case 'kunci': kunci(o.pesan); break;
      case 'buka':
        if (o.ok) { layarKunci.classList.remove('buka'); aturLanggar(0, o.maks); toast('Kunci dibuka pengawas.', 'sukses'); }
        else akar.querySelector('.g-kunci').textContent = o.pesan || 'Sandi salah.';
        break;
      case 'keluar':
        if (!o.ok) bukaKeluar(o.pesan || 'Sandi salah.');
        break;
      case 'minta_sandi_keluar': bukaKeluar(o.pesan); break;
    }
  });

  // jam, koneksi, baterai
  const detak = () => {
    if (!elJam) return;
    const d = new Date();
    elJam.textContent = d.toLocaleTimeString('id-ID', { hour12: false });
    elTitik.classList.toggle('mati', !navigator.onLine);
    elTitik.title = navigator.onLine ? 'Terhubung' : 'Tidak ada koneksi';
  };
  const baterai = async () => {
    try {
      if (!navigator.getBattery) return;
      const b = await navigator.getBattery();
      const tulis = () => { elBaterai.textContent = `${b.charging ? '⚡' : '🔋'}${Math.round(b.level * 100)}%`; };
      tulis(); b.onlevelchange = tulis; b.onchargingchange = tulis;
    } catch (e) { /* abaikan */ }
  };

  const mulai = () => {
    pasang();
    detak(); setInterval(detak, 1000); baterai();
    // halaman yang mengganti seluruh <html> bisa membuang bilah → pasang lagi
    new MutationObserver(() => { if (!host.isConnected) (document.documentElement || document).appendChild(host); })
      .observe(document, { childList: true, subtree: false });
    addEventListener('online', () => toast('Koneksi tersambung kembali.', 'sukses'));
    addEventListener('offline', () => toast('Koneksi internet terputus!', 'bahaya'));
    kirim({ aksi: 'siap' });
  };

  // blokir seret file/teks keluar & menu konteks
  addEventListener('contextmenu', (e) => e.preventDefault(), true);
  addEventListener('dragstart', (e) => { if (e.dataTransfer && e.target && e.target.tagName === 'A') e.preventDefault(); }, true);

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', mulai, { once: true });
  else mulai();
})();
