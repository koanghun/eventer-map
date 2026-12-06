import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { ArrowLeft, ExternalLink, Flag, Mail, ScrollText, ShieldCheck } from 'lucide-react';
import LegalSections, { PRIVACY_SECTIONS, TERMS_SECTIONS } from '../components/common/LegalSections';
import { CONTACT_EMAIL, useInfringementReportHref } from '../components/common/ContactLinks';

const GOOGLE_API_USER_DATA_POLICY_URL = 'https://developers.google.com/terms/api-services-user-data-policy';
const linkClassName = 'inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline';

/** `/terms`·`/privacy`: 로그인 없이 열리는 고정 URL (Google OAuth 심사·외부 링크용). */
export default function LegalPage({ doc }: { doc: 'terms' | 'privacy' }) {
    const { t } = useTranslation();
    const reportHref = useInfringementReportHref();

    return (
        <main className="flex-1 min-h-0 overflow-y-auto">
            <article className="mx-auto flex max-w-3xl flex-col gap-6 px-4 py-6 md:px-8 md:py-10">
                <Link to="/" className="inline-flex w-fit items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground hover:underline">
                    <ArrowLeft className="w-4 h-4 shrink-0" aria-hidden="true" />
                    {t('legal.backToMap')}
                </Link>

                <header>
                    <h2 className="text-2xl font-bold text-foreground">{t(`${doc}.title`)}</h2>
                    <p className="mt-1 text-sm text-muted-foreground">{t(`${doc}.effectiveDate`)}</p>
                </header>

                <LegalSections doc={doc} sections={doc === 'terms' ? TERMS_SECTIONS : PRIVACY_SECTIONS} />

                <footer className="flex flex-wrap gap-x-5 gap-y-2 border-t border-border pt-4">
                    {doc === 'privacy' ? (
                        <>
                            <a href={GOOGLE_API_USER_DATA_POLICY_URL} target="_blank" rel="noopener noreferrer" className={linkClassName}>
                                <ExternalLink className="w-4 h-4 shrink-0" aria-hidden="true" />
                                {t('privacy.googlePolicyLink')}
                            </a>
                            <Link to="/terms" className={linkClassName}>
                                <ScrollText className="w-4 h-4 shrink-0" aria-hidden="true" />
                                {t('footer.terms')}
                            </Link>
                        </>
                    ) : (
                        <>
                            <a href={reportHref} className={linkClassName}>
                                <Flag className="w-4 h-4 shrink-0" aria-hidden="true" />
                                {t('terms.reportLink')}
                            </a>
                            <Link to="/privacy" className={linkClassName}>
                                <ShieldCheck className="w-4 h-4 shrink-0" aria-hidden="true" />
                                {t('footer.privacy')}
                            </Link>
                        </>
                    )}
                    <a href={`mailto:${CONTACT_EMAIL}`} className={linkClassName}>
                        <Mail className="w-4 h-4 shrink-0" aria-hidden="true" />
                        {CONTACT_EMAIL}
                    </a>
                </footer>
            </article>
        </main>
    );
}
