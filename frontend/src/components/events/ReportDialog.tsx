import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Loader2 } from 'lucide-react';
import { toast } from '../../store/useToastStore';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { Textarea } from '../ui/textarea';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { useReportEventThread, useReportEventThreadReply } from '../../api/generated/threads/threads';
import { ContentReportReason } from '../../api/generated/model';

// 백엔드(maxReportNoteRunes) 및 OpenAPI maxLength 와 동일
const MAX_NOTE_LENGTH = 500;

export const REPORT_REASONS = Object.values(ContentReportReason);

export type ReportTarget = { kind: 'thread' | 'reply'; id: string };

interface ReportDialogProps {
    target: ReportTarget | null;
    onClose: () => void;
}

export default function ReportDialog({ target, onClose }: ReportDialogProps) {
    const { t } = useTranslation();
    const [reason, setReason] = useState<ContentReportReason | null>(null);
    const [note, setNote] = useState('');

    const close = () => {
        setReason(null);
        setNote('');
        onClose();
    };
    const mutation = {
        onSuccess: () => {
            toast.success(t('eventDetail.thread.report.done', 'Report sent. An admin will review it.'));
            close();
        },
        onError: (err: unknown) => toast.apiError(err, t('eventDetail.thread.report.failed', 'Failed to send the report.')),
    };
    const threadReport = useReportEventThread({ mutation });
    const replyReport = useReportEventThreadReply({ mutation });
    const isPending = threadReport.isPending || replyReport.isPending;

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        if (!target || !reason || isPending) return;
        const data = { reason, ...(note.trim() ? { note: note.trim() } : {}) };
        if (target.kind === 'thread') {
            threadReport.mutate({ threadId: target.id, data });
        } else {
            replyReport.mutate({ replyId: target.id, data });
        }
    };

    return (
        <Dialog open={target !== null} onOpenChange={(open) => !open && close()}>
            <DialogContent className="sm:max-w-md bg-background text-foreground">
                <DialogHeader>
                    <DialogTitle>{t('eventDetail.thread.report.title', 'Report this post')}</DialogTitle>
                    <DialogDescription>
                        {t('eventDetail.thread.report.description', 'An admin will review it. The post stays visible until then.')}
                    </DialogDescription>
                </DialogHeader>
                <form onSubmit={handleSubmit} className="space-y-3">
                    <fieldset className="space-y-1.5">
                        <legend className="text-sm font-semibold mb-1">{t('eventDetail.thread.report.reason', 'Reason')}</legend>
                        {REPORT_REASONS.map((r) => (
                            <label
                                key={r}
                                className={cn(
                                    'flex items-center gap-2 rounded-lg border px-3 py-2 text-sm cursor-pointer transition-colors',
                                    reason === r ? 'border-primary bg-primary/5' : 'border-border hover:border-primary/50',
                                )}
                            >
                                <input
                                    type="radio"
                                    name="report-reason"
                                    value={r}
                                    checked={reason === r}
                                    onChange={() => setReason(r)}
                                    className="accent-primary"
                                />
                                {t(`eventDetail.thread.report.reasons.${r}`)}
                            </label>
                        ))}
                    </fieldset>
                    <Textarea
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                        placeholder={t('eventDetail.thread.report.notePlaceholder', 'Details (optional)')}
                        aria-label={t('eventDetail.thread.report.notePlaceholder', 'Details (optional)')}
                        maxLength={MAX_NOTE_LENGTH}
                        rows={3}
                        className="resize-none text-sm"
                    />
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="ghost" onClick={close} disabled={isPending}>
                            {t('buttons.cancel', 'Cancel')}
                        </Button>
                        <Button type="submit" variant="destructive" disabled={!reason || isPending}>
                            {isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                            {t('eventDetail.thread.report.submit', 'Report')}
                        </Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
