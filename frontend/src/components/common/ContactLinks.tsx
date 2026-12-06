import { Flag, Mail, ScrollText, ShieldCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { cn } from '../../lib/utils';
import { useTermsDialogStore } from '../../store/useTermsDialogStore';

export const CONTACT_EMAIL = 'eventermap.official@gmail.com';
const X_HANDLE = 'eventermap';

const linkClassName = 'inline-flex items-center gap-1.5 hover:text-foreground hover:underline';

export function useInfringementReportHref(): string {
    const { t } = useTranslation();
    const subject = encodeURIComponent(t('terms.reportMail.subject'));
    const body = encodeURIComponent(t('terms.reportMail.body').replace(/\r?\n/g, '\r\n'));
    return `mailto:${CONTACT_EMAIL}?subject=${subject}&body=${body}`;
}

/** `onNavigate`: closes a hosting dialog when the privacy link changes the route. */
export default function ContactLinks({ className, onNavigate }: { className?: string; onNavigate?: () => void }) {
    const { t } = useTranslation();
    const openTerms = useTermsDialogStore((state) => state.setOpen);
    const reportHref = useInfringementReportHref();

    return (
        <address className={cn('flex flex-wrap items-center gap-x-4 gap-y-1 not-italic text-xs text-muted-foreground', className)}>
            <a href={`mailto:${CONTACT_EMAIL}`} className={linkClassName} title={t('footer.contactEmail')}>
                <Mail className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                {CONTACT_EMAIL}
            </a>
            <a
                href={`https://x.com/${X_HANDLE}`}
                target="_blank"
                rel="noopener noreferrer"
                className={linkClassName}
                title={t('footer.officialX')}
            >
                <svg viewBox="0 0 24 24" className="w-3 h-3 shrink-0" fill="currentColor" aria-hidden="true">
                    <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
                </svg>
                @{X_HANDLE}
            </a>
            <button type="button" onClick={() => openTerms(true)} className={linkClassName}>
                <ScrollText className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                {t('footer.terms')}
            </button>
            <Link to="/privacy" onClick={onNavigate} className={linkClassName}>
                <ShieldCheck className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                {t('footer.privacy')}
            </Link>
            <a href={reportHref} className={linkClassName}>
                <Flag className="w-3.5 h-3.5 shrink-0" aria-hidden="true" />
                {t('footer.reportInfringement')}
            </a>
        </address>
    );
}
