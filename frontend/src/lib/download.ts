// 일부 브라우저(Safari 등)는 click 직후 object URL을 해제하면 다운로드를 취소하므로 충분히 늦게 해제한다.
const REVOKE_DELAY_MS = 10_000;

export function downloadFile(file: File): void {
    const url = URL.createObjectURL(file);
    const a = document.createElement('a');
    a.href = url;
    a.download = file.name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), REVOKE_DELAY_MS);
}
