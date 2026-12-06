import { useTranslation } from 'react-i18next';
import { Flag } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { useTermsDialogStore } from '../../store/useTermsDialogStore';
import { useInfringementReportHref } from './ContactLinks';

const TERMS_SECTIONS: { key: string; itemCount: number }[] = [
    { key: 'about', itemCount: 2 },
    { key: 'account', itemCount: 2 },
    { key: 'userContent', itemCount: 3 },
    { key: 'prohibited', itemCount: 5 },
    { key: 'removal', itemCount: 3 },
    { key: 'report', itemCount: 3 },
    { key: 'disclaimer', itemCount: 2 },
    { key: 'changes', itemCount: 1 },
];

export default function TermsDialog() {
    const { t } = useTranslation();
    const isOpen = useTermsDialogStore((state) => state.isOpen);
    const setOpen = useTermsDialogStore((state) => state.setOpen);
    const reportHref = useInfringementReportHref();

    return (
        <Dialog open={isOpen} onOpenChange={setOpen}>
            <DialogContent className="sm:max-w-xl bg-background text-foreground">
                <DialogHeader>
                    <DialogTitle className="text-xl font-bold">{t('terms.title')}</DialogTitle>
                    <DialogDescription>{t('terms.effectiveDate')}</DialogDescription>
                </DialogHeader>

                <ol className="flex flex-col gap-4">
                    {TERMS_SECTIONS.map(({ key, itemCount }, index) => (
                        <li key={key}>
                            <h3 className="text-sm font-semibold text-foreground">
                                {index + 1}. {t(`terms.sections.${key}.title`)}
                            </h3>
                            <ul className="mt-1.5 list-disc space-y-1 pl-5 text-sm text-muted-foreground">
                                {Array.from({ length: itemCount }, (_, i) => (
                                    <li key={i}>{t(`terms.sections.${key}.item${i + 1}`)}</li>
                                ))}
                            </ul>
                        </li>
                    ))}
                </ol>

                <div className="border-t border-border pt-3">
                    <a
                        href={reportHref}
                        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                    >
                        <Flag className="w-4 h-4 shrink-0" aria-hidden="true" />
                        {t('terms.reportLink')}
                    </a>
                </div>
            </DialogContent>
        </Dialog>
    );
}
