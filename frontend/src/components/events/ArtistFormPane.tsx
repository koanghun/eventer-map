import { useState, useRef } from 'react';
import { ArrowLeft, Save, Loader2, Mic2, ImagePlus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { ScrollArea } from '../ui/scroll-area';
import { usePostArtists, getGetArtistsQueryKey } from '../../api/generated/artists/artists';
import { toast } from '../../store/useToastStore';
import { cn } from '../../lib/utils';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { ArtistInputGender, type Artist, type ArtistInput } from '../../api/generated/model';

const MAX_PROFILE_IMAGE_SIZE = 5 * 1024 * 1024; // 5MB
const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png'];

interface ArtistFormPaneProps {
    initialName: string;
    onBack: () => void;
    onCreated: (artist: Artist) => void;
}

const GENDER_OPTIONS: ArtistInputGender[] = [
    ArtistInputGender.FEMALE,
    ArtistInputGender.MALE,
    ArtistInputGender.MIXED,
    ArtistInputGender.UNKNOWN,
];

export default function ArtistFormPane({ initialName, onBack, onCreated }: ArtistFormPaneProps) {
    const { t } = useTranslation();
    const queryClient = useQueryClient();
    const fileInputRef = useRef<HTMLInputElement>(null);

    const [officialName, setOfficialName] = useState(initialName);
    const [hiragana, setHiragana] = useState('');
    const [disambiguation, setDisambiguation] = useState('');
    const [gender, setGender] = useState<ArtistInputGender>(ArtistInputGender.FEMALE);
    const [profileImage, setProfileImage] = useState<File | undefined>(undefined);
    const previewUrl = useObjectUrl(profileImage);

    const { mutateAsync: createArtist, isPending } = usePostArtists();

    const handleImageChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        if (!file) return;

        if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
            toast.error(t('artistForm.invalidImageType', 'Only JPG or PNG images are allowed.'));
            e.target.value = '';
            return;
        }

        if (file.size > MAX_PROFILE_IMAGE_SIZE) {
            toast.error(t('artistForm.imageTooLarge', 'Profile image must be 5MB or smaller.'));
            e.target.value = '';
            return;
        }

        setProfileImage(file);
    };

    const handleRemoveImage = () => {
        setProfileImage(undefined);
        if (fileInputRef.current) {
            fileInputRef.current.value = '';
        }
    };

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();

        const trimmedName = officialName.trim();
        if (!trimmedName || !gender) {
            toast.error(t('artistForm.missingFields', 'Official name and gender are required.'));
            return;
        }

        const payload: ArtistInput = {
            officialName: trimmedName,
            gender,
            hiragana: hiragana.trim() || undefined,
            disambiguation: disambiguation.trim() || undefined,
            profileImage,
        };

        try {
            const created = await createArtist({ data: payload });
            queryClient.invalidateQueries({ queryKey: getGetArtistsQueryKey() });
            toast.success(t('artistForm.createSuccess', 'New performer registered and added to the list.'));
            onCreated(created);
        } catch (error: any) {
            toast.apiError(error, t('artistForm.createFail', 'Failed to register performer.'));
        }
    };

    return (
        <div className="w-full h-full flex flex-col animate-in fade-in slide-in-from-left-4 duration-300 overflow-hidden">
            {/* Header (좌측 상단 뒤로가기 버튼) */}
            <div className="flex items-center gap-2 p-4 border-b border-border/50 shrink-0">
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    onClick={onBack}
                    className="rounded-full w-8 h-8 hover:bg-muted shrink-0"
                    disabled={isPending}
                    title={t('buttons.back', 'Back')}
                    aria-label={t('buttons.back', 'Back')}
                >
                    <ArrowLeft className="w-4 h-4 text-foreground" />
                </Button>
                <h2 className="font-bold text-lg text-primary flex items-center gap-1.5 min-w-0">
                    <Mic2 className="w-4 h-4 shrink-0" />
                    <span className="truncate">{t('artistForm.title', 'Register New Performer')}</span>
                </h2>
            </div>

            <ScrollArea className="flex-1 min-h-0">
                <form onSubmit={handleSubmit} className="flex flex-col gap-4 p-3 px-4 w-full min-w-0">
                    <div className="flex flex-col gap-3">
                        <div className="space-y-1">
                            <Label htmlFor="artist-official-name" className="text-xs font-bold text-muted-foreground">
                                {t('artistForm.fields.officialName', 'Official Name')} <span className="text-destructive">*</span>
                            </Label>
                            <Input
                                id="artist-official-name"
                                value={officialName}
                                onChange={(e) => setOfficialName(e.target.value)}
                                placeholder={t('artistForm.fields.officialNamePlaceholder', 'Official performer name')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                                autoFocus
                            />
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="artist-hiragana" className="text-xs font-bold text-muted-foreground">
                                {t('artistForm.fields.hiragana', 'Hiragana (Reading)')}
                            </Label>
                            <Input
                                id="artist-hiragana"
                                value={hiragana}
                                onChange={(e) => setHiragana(e.target.value)}
                                placeholder={t('artistForm.fields.hiraganaPlaceholder', 'e.g., ぱふゅーむ (optional)')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                        </div>

                        <div className="space-y-1">
                            <Label htmlFor="artist-disambiguation" className="text-xs font-bold text-muted-foreground">
                                {t('artistForm.fields.disambiguation', 'Affiliation / Disambiguation (Optional)')}
                            </Label>
                            <Input
                                id="artist-disambiguation"
                                value={disambiguation}
                                maxLength={100}
                                onChange={(e) => setDisambiguation(e.target.value)}
                                placeholder={t('artistForm.fields.disambiguationPlaceholder', 'e.g., Solo singer, LE SSERAFIM, Voice actor')}
                                className="h-8 text-xs bg-background border-input"
                                disabled={isPending}
                            />
                        </div>

                        <div className="space-y-1">
                            <Label className="text-xs font-bold text-muted-foreground">
                                {t('artistForm.fields.gender', 'Gender')} <span className="text-destructive">*</span>
                            </Label>
                            <div className="grid grid-cols-4 gap-1.5">
                                {GENDER_OPTIONS.map((option) => (
                                    <Button
                                        key={option}
                                        type="button"
                                        variant={gender === option ? 'default' : 'outline'}
                                        size="sm"
                                        onClick={() => setGender(option)}
                                        disabled={isPending}
                                        className={cn(
                                            'h-8 text-xs px-2 font-medium min-w-0',
                                            gender === option
                                                ? 'bg-primary text-primary-foreground'
                                                : 'bg-background text-muted-foreground hover:text-foreground'
                                        )}
                                    >
                                        {t(`artistForm.fields.genderOptions.${option}`, option)}
                                    </Button>
                                ))}
                            </div>
                        </div>

                        {/* 프로필 이미지 업로드 (최대 5MB, JPG/PNG) */}
                        <div className="space-y-1.5 min-w-0">
                            <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5">
                                <Label htmlFor="artist-profile-image" className="text-xs font-bold text-muted-foreground">
                                    {t('artistForm.fields.profileImage', 'Profile Image (Optional)')}
                                </Label>
                                <span className="text-[10px] text-muted-foreground">
                                    {t('artistForm.fields.profileImageHint', 'JPG, PNG only / Max 5MB')}
                                </span>
                            </div>
                            <p className="text-[10px] leading-snug text-muted-foreground">
                                {t('artistForm.fields.profileImageRightsNotice', 'Only upload images you own or have permission to use. Images reported for rights infringement may be removed without notice.')}
                            </p>
                            <input
                                ref={fileInputRef}
                                id="artist-profile-image"
                                type="file"
                                accept="image/jpeg,image/png"
                                onChange={handleImageChange}
                                className="hidden"
                                disabled={isPending}
                            />
                            {profileImage && previewUrl ? (
                                <div className="flex items-center justify-between gap-2 p-2 rounded-md border border-border bg-muted/30 min-w-0">
                                    <div className="flex items-center gap-2 min-w-0 flex-1">
                                        <img
                                            src={previewUrl}
                                            alt={officialName || 'Preview'}
                                            className="w-9 h-9 rounded-full object-cover border border-border shrink-0"
                                        />
                                        <span
                                            className="text-xs truncate text-foreground"
                                            title={profileImage.name}
                                        >
                                            {profileImage.name}
                                        </span>
                                    </div>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon"
                                        onClick={handleRemoveImage}
                                        disabled={isPending}
                                        className="h-7 w-7 shrink-0 text-muted-foreground hover:text-destructive"
                                    >
                                        <X className="w-3.5 h-3.5" />
                                    </Button>
                                </div>
                            ) : (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    onClick={() => fileInputRef.current?.click()}
                                    disabled={isPending}
                                    className="h-8 w-full border-dashed text-xs text-muted-foreground hover:text-primary"
                                >
                                    <ImagePlus className="w-3.5 h-3.5 mr-1.5" />
                                    {t('artistForm.fields.selectImage', 'Select Image')}
                                </Button>
                            )}
                        </div>
                    </div>

                    <Button
                        type="submit"
                        disabled={isPending}
                        className="w-full font-bold shadow-sm h-9 bg-primary text-primary-foreground hover:bg-primary/90 mt-2"
                    >
                        {isPending ? <Loader2 className="w-4 h-4 mr-2 animate-spin" /> : <Save className="w-4 h-4 mr-2" />}
                        {t('buttons.register', 'Register')}
                    </Button>
                </form>
            </ScrollArea>
        </div>
    );
}
