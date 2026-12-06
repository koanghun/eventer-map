import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { Flag, ShieldCheck } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { useTermsDialogStore } from '../../store/useTermsDialogStore';
import { useInfringementReportHref } from './ContactLinks';
import LegalSections, { TERMS_SECTIONS } from './LegalSections';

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

                <LegalSections doc="terms" sections={TERMS_SECTIONS} />

                <div className="flex flex-wrap gap-x-4 gap-y-1.5 border-t border-border pt-3">
                    <a
                        href={reportHref}
                        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                    >
                        <Flag className="w-4 h-4 shrink-0" aria-hidden="true" />
                        {t('terms.reportLink')}
                    </a>
                    <Link
                        to="/privacy"
                        onClick={() => setOpen(false)}
                        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                    >
                        <ShieldCheck className="w-4 h-4 shrink-0" aria-hidden="true" />
                        {t('footer.privacy')}
                    </Link>
                </div>
            </DialogContent>
        </Dialog>
    );
}
