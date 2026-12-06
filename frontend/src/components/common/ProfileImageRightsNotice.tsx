import { useTranslation } from 'react-i18next';
import { useTermsDialogStore } from '../../store/useTermsDialogStore';

export default function ProfileImageRightsNotice() {
    const { t } = useTranslation();
    const openTerms = useTermsDialogStore((state) => state.setOpen);

    return (
        <p className="text-[10px] leading-snug text-muted-foreground">
            {t('artistForm.fields.profileImageRightsNotice', 'Only upload images you own or have permission to use. Images reported for rights infringement may be removed without notice.')}{' '}
            <button type="button" onClick={() => openTerms(true)} className="underline hover:text-foreground">
                {t('footer.terms', 'Terms of Use')}
            </button>
        </p>
    );
}
