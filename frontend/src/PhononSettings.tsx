import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Browser } from '@wailsio/runtime';
import { CancelPhononDownload, ClosePhononInstaller, GetPhononStatus, OpenPhononInstaller, StartPhononDownload, VerifyPhononToken } from '../bindings/dkst-text-flow/internal/app/app';
import { Settings } from '../bindings/dkst-text-flow/internal/ai/models';
import { Status } from '../bindings/dkst-text-flow/internal/phonon/models';
import { Language } from './i18n';

const messages = {
    en: {
        title: 'Install Phonon', manage: 'Install language models', language: 'Speech language', empty: 'Install a language model first', missing: 'The selected model is not installed. Choose an installed language.',
        speed: 'Speaking speed', speedHint: '−5 slower · 0 normal · +5 faster. Relative delivery, not playback speed.',
        token: 'Hugging Face token', verify: 'Verify token', verifying: 'Verifying…', verified: 'Token verified. Choose a language to download.', ephemeral: 'Used only in this installation session. Your token is never saved.',
        license: 'Phonon 40m models use CC BY-NC 4.0 (non-commercial). Accept the terms on each model’s Hugging Face page before downloading.',
        tokenLink: 'Create a read token', modelLink: 'Model & access terms',
        download: 'Download', retry: 'Retry', installed: 'Installed', repair: 'Install runtime', cancel: 'Cancel download', close: 'Close',
        closeBusy: 'Closing will cancel the current download and discard the token. Completed models will be kept.',
        ready: 'Runtime ready · offline speech available', notReady: 'The runtime is installed automatically with the first language.', loading: 'Checking Phonon…',
        unavailable: 'Could not check Phonon. Try again.', refresh: 'Refresh',
        platform: 'No official Phonon executable is available for this platform.', macos: 'Phonon requires macOS 15 or later.', cpu: 'Phonon requires an x86-64-v3 CPU (including AVX2, FMA and F16C).', windows: 'Phonon requires Windows 10 or later.',
        token_invalid: 'The token is invalid or expired.', token_required: 'Verify a Hugging Face token first.',
        model_access_denied: 'This token cannot access the model. Accept its terms and check the token’s read permissions.',
        network_error: 'Could not connect. Check your connection and try again.', rate_limited: 'Too many requests. Wait a moment and retry.',
        server_error: 'The download server returned an error. Please retry.', storage_error: 'Could not write files. Check disk space and folder permissions.',
        download_incomplete: 'The download was interrupted. Please retry.', file_size_mismatch: 'The downloaded file is incomplete. Please retry.',
        file_checksum_mismatch: 'File verification failed. Please retry.', runtime_archive_invalid: 'Could not read the runtime archive. Please retry.',
        download_busy: 'Another download is finishing. Please wait.', session_closed: 'The installation session has closed. Open it again.',
    },
    ko: {
        title: 'Phonon 설치', manage: '언어 모델 설치', language: '발화 언어', empty: '먼저 언어 모델을 설치하세요', missing: '선택한 모델이 설치되어 있지 않습니다. 설치된 언어를 선택하세요.',
        speed: '발화 속도', speedHint: '−5 느리게 · 0 보통 · +5 빠르게. 재생 배속이 아닌 상대 발화 속도입니다.',
        token: 'Hugging Face 토큰', verify: '토큰 확인', verifying: '확인 중…', verified: '토큰을 확인했습니다. 다운로드할 언어를 선택하세요.', ephemeral: '이번 설치에서만 사용하며 토큰을 저장하지 않습니다.',
        license: 'Phonon 40m 모델은 CC BY-NC 4.0(비상업용) 라이선스입니다. 다운로드할 모델의 Hugging Face 페이지에서 약관에 먼저 동의하세요.',
        tokenLink: '읽기 토큰 만들기', modelLink: '모델 및 접근 약관',
        download: '다운로드', retry: '다시 시도', installed: '설치 완료', repair: '런타임 설치', cancel: '다운로드 취소', close: '닫기',
        closeBusy: '닫으면 진행 중인 다운로드를 취소하고 토큰을 지웁니다. 설치가 완료된 모델은 유지됩니다.',
        ready: '런타임 준비 완료 · 오프라인 발화 가능', notReady: '첫 언어 다운로드 시 런타임을 함께 설치합니다.', loading: 'Phonon 상태 확인 중…',
        unavailable: 'Phonon 상태를 확인하지 못했습니다. 다시 시도하세요.', refresh: '새로 고침',
        platform: '이 환경에 맞는 공식 Phonon 실행 파일이 없습니다.', macos: 'Phonon은 macOS 15 이상에서 사용할 수 있습니다.', cpu: 'Phonon은 AVX2·FMA·F16C 등을 지원하는 x86-64-v3 CPU가 필요합니다.', windows: 'Phonon은 Windows 10 이상에서 사용할 수 있습니다.',
        token_invalid: '유효하지 않거나 만료된 토큰입니다.', token_required: '먼저 Hugging Face 토큰을 확인하세요.',
        model_access_denied: '이 토큰으로 모델에 접근할 수 없습니다. 모델 약관 동의와 토큰의 읽기 권한을 확인하세요.',
        network_error: '연결하지 못했습니다. 네트워크를 확인한 뒤 다시 시도하세요.', rate_limited: '요청이 너무 많습니다. 잠시 후 다시 시도하세요.',
        server_error: '다운로드 서버 오류입니다. 다시 시도하세요.', storage_error: '파일을 저장하지 못했습니다. 디스크 공간과 폴더 권한을 확인하세요.',
        download_incomplete: '다운로드가 중단되었습니다. 다시 시도하세요.', file_size_mismatch: '파일이 완전하지 않습니다. 다시 다운로드하세요.',
        file_checksum_mismatch: '파일 검증에 실패했습니다. 다시 다운로드하세요.', runtime_archive_invalid: '런타임 압축 파일을 읽지 못했습니다. 다시 시도하세요.',
        download_busy: '다른 다운로드를 마무리하고 있습니다. 잠시 기다려 주세요.', session_closed: '설치 세션이 끝났습니다. 설치 창을 다시 여세요.',
    },
};

export const phononTestText: Record<string, string> = {
    en: 'Hello! This is a Phonon voice test.', ko: '안녕하세요. Phonon 음성 테스트입니다.', ja: 'こんにちは。Phononの音声テストです。',
    fr: 'Bonjour, ceci est un test de voix.', de: 'Hallo, dies ist ein Sprachtest.', es: 'Hola, esta es una prueba de voz.',
    pt: 'Olá, este é um teste de voz.', ar: 'مرحباً، هذا اختبار للصوت.', nl: 'Hallo, dit is een stemtest.', fi: 'Hei, tämä on äänitesti.',
    hi: 'नमस्ते, यह आवाज़ का परीक्षण है।', it: 'Ciao, questa è una prova vocale.', no: 'Hei, dette er en stemmetest.', pl: 'Cześć, to jest test głosu.', sv: 'Hej, det här är ett rösttest.',
};

type Props = { settings: Settings; language: Language; onChange: (patch: Partial<Settings>) => void };

export default function PhononSettings({ settings, language, onChange }: Props) {
    const m = messages[language];
    const [status, setStatus] = useState<Status | null>(null);
    const [open, setOpen] = useState(false);
    const [opening, setOpening] = useState(false);
    const [token, setToken] = useState('');
    const [verifying, setVerifying] = useState(false);
    const [error, setError] = useState('');
    const [loadError, setLoadError] = useState(false);
    const [starting, setStarting] = useState(false);
    const generation = useRef(0);
    const dialog = useRef<HTMLElement>(null);
    const trigger = useRef<HTMLButtonElement>(null);

    const errorText = (err: unknown) => {
        const code = String(err).replace(/^.*?RuntimeError:\s*/i, '').replace(/^Error:\s*/i, '').split(/[\s(:]/)[0];
        return m[code as keyof typeof m] || m.server_error;
    };
    const refresh = async () => {
        try { setStatus(await GetPhononStatus()); setLoadError(false); }
        catch { setLoadError(true); }
    };

    useEffect(() => {
        let active = true;
        GetPhononStatus().then(value => { if (active) setStatus(value); }).catch(() => { if (active) setLoadError(true); });
        return () => { active = false; generation.current++; void ClosePhononInstaller(); };
    }, []);

    useEffect(() => {
        if (!open) return;
        let active = true;
        let pending = false;
        const timer = window.setInterval(async () => {
            if (pending) return;
            pending = true;
            try { const value = await GetPhononStatus(); if (active) { setStatus(value); setLoadError(false); } }
            catch { if (active) setLoadError(true); }
            finally { pending = false; }
        }, 600);
        return () => { active = false; window.clearInterval(timer); };
    }, [open]);

    useEffect(() => {
        if (open) dialog.current?.querySelector<HTMLInputElement>('input[type="password"]')?.focus();
    }, [open]);

    async function showInstaller() {
        const id = ++generation.current;
        setError(''); setToken(''); setOpening(true);
        try { const value = await OpenPhononInstaller(); if (id === generation.current) { setStatus(value); setOpen(true); } }
        catch (err) { if (id === generation.current) setError(errorText(err)); }
        finally { if (id === generation.current) setOpening(false); }
    }

    async function closeInstaller() {
        generation.current++; setToken(''); setVerifying(false); setStarting(false);
        setOpen(false); setError('');
        // Closing explicitly cancels outstanding requests and drops the token.
        await ClosePhononInstaller();
        await refresh();
        trigger.current?.focus();
    }

    async function verify() {
        const id = generation.current;
        setVerifying(true); setError('');
        try { await VerifyPhononToken(token); if (id === generation.current) await refresh(); }
        catch (err) { if (id === generation.current) setError(errorText(err)); }
        finally { if (id === generation.current) { setToken(''); setVerifying(false); } }
    }

    async function download(code: string) {
        const id = generation.current;
        setError(''); setStarting(true);
        try { await StartPhononDownload(code); if (id === generation.current) await refresh(); }
        catch (err) { if (id === generation.current) setError(errorText(err)); }
        finally { if (id === generation.current) setStarting(false); }
    }

    const installed = status?.languages?.filter(item => item.installed) || [];
    const selected = installed.some(item => item.code === settings.ttsPhononLanguage);
    const unsupported = status && !status.supported ? m[status.reason as keyof typeof m] || m.platform : '';

    return <>
        <div className="settings-form-grid">
            <label>{m.language}
                <select aria-label={m.language} value={selected ? settings.ttsPhononLanguage : ''} disabled={!status?.supported || !installed.length}
                    onChange={event => onChange({ ttsPhononLanguage: event.target.value })}>
                    {!selected && <option value="">{installed.length ? m.missing : m.empty}</option>}
                    {installed.map(item => <option key={item.code} value={item.code}>{language === 'ko' ? item.koreanName : item.name}</option>)}
                </select>
            </label>
            <label>{m.speed} ({settings.ttsPhononSpeed > 0 ? '+' : ''}{settings.ttsPhononSpeed || 0})
                <input aria-label={m.speed} type="range" min={-5} max={5} step={1} value={settings.ttsPhononSpeed || 0}
                    onChange={event => onChange({ ttsPhononSpeed: Number(event.target.value) })} />
                <span className="field-hint">{m.speedHint}</span>
            </label>
        </div>
        <div className="tts-model-status-section">
            <span>{unsupported || (loadError ? m.unavailable : !status ? m.loading : status.runtimeReady ? m.ready : m.notReady)}</span>
            <button ref={trigger} type="button" className="tts-model-download-btn" disabled={!status?.supported || opening} onClick={() => void showInstaller()}>{m.manage}</button>
            {loadError && <button type="button" onClick={() => void refresh()}>{m.refresh}</button>}
            {!open && error && <p role="alert" className="phonon-error">{error}</p>}
        </div>
        {open && createPortal(<div className="modal-backdrop phonon-backdrop">
            <section className="modal phonon-modal" ref={dialog} role="dialog" aria-modal="true" aria-labelledby="phonon-title"
                onKeyDown={event => {
                    if (event.key === 'Escape') { event.stopPropagation(); void closeInstaller(); }
                    if (event.key === 'Tab') {
                        const controls = Array.from(dialog.current?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), a[href]') || []);
                        const first = controls[0], last = controls[controls.length - 1];
                        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
                        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
                    }
                }}>
                <header className="phonon-header"><h2 id="phonon-title">{m.title}</h2><button type="button" onClick={() => void closeInstaller()}>{m.close}</button></header>
                <p className="field-hint">{m.license}</p>
                <div className="phonon-token-section">
                    <label>{m.token}<input type="password" autoComplete="off" spellCheck={false} value={token}
                        disabled={verifying || status?.busy} onChange={event => setToken(event.target.value)}
                        onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); if (token.trim()) void verify(); } }} /></label>
                    <button type="button" disabled={!token.trim() || verifying || status?.busy} onClick={() => void verify()}>{verifying ? m.verifying : m.verify}</button>
                </div>
                <p className="field-hint">{m.ephemeral} <button type="button" className="phonon-link" onClick={() => void Browser.OpenURL('https://huggingface.co/settings/tokens')}>{m.tokenLink}</button></p>
                {status?.tokenVerified && <p className="phonon-verified" role="status">{m.verified}</p>}
                {(error || loadError) && <p role="alert" className="phonon-error">{error || m.unavailable}</p>}
                <div className="phonon-language-grid">
                    {status?.languages?.map(item => <article key={item.code} className={`phonon-language ${item.installed ? 'installed' : ''}`}>
                        <div className="phonon-language-title"><strong>{language === 'ko' ? item.koreanName : item.name}</strong><span>{item.code.toUpperCase()}</span></div>
                        <button type="button" className="phonon-link" onClick={() => void Browser.OpenURL(item.modelUrl)}>{m.modelLink}</button>
                        {item.status === 'downloading' ? <>
                            <progress max={100} value={item.progress} aria-label={language === 'ko' ? item.koreanName : item.name} />
                            <span className="field-hint">{Math.round(item.progress)}% · {item.currentFile}</span>
                            <button type="button" onClick={() => void CancelPhononDownload().catch(err => setError(errorText(err)))}>{m.cancel}</button>
                        </> : <button type="button" disabled={(item.installed && status.runtimeReady) || !status.supported || !status.tokenVerified || status.busy || starting || verifying || !!token.trim()}
                            onClick={() => void download(item.code)}>{item.installed ? (status.runtimeReady ? m.installed : m.repair) : item.status === 'error' ? m.retry : m.download}</button>}
                        {item.status === 'error' && <p className="phonon-error" role="alert">{errorText(item.error)}</p>}
                    </article>)}
                </div>
                {status?.busy && <p className="field-hint">{m.closeBusy}</p>}
            </section>
        </div>, document.body)}
    </>;
}
