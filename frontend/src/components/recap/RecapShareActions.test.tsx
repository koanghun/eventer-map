import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import RecapShareActions from './RecapShareActions';
import type { UserRecap } from '../../api/generated/model';

const mockRender = jest.fn();
jest.mock('../../lib/recapGif', () => ({
    renderRecapGif: (content: unknown) => mockRender(content),
}));

const recap: UserRecap = {
    year: 2026,
    eventCount: 2,
    venueCount: 1,
    regionCount: 1,
    artistCount: 1,
    monthlyEventCounts: [0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0],
    topVenues: [{ venueId: 'v1', name: 'Big Sight', eventCount: 2 }],
    topRegions: [{ prefectureCode: 13, eventCount: 2 }],
    topArtists: [{ artistId: 'a1', name: 'Some Band', eventCount: 1 }],
    timeline: [
        { eventId: 'e1', title: 'Live', startTime: '2026-03-29T03:00:00Z', venueName: 'Big Sight', latitude: 35.63, longitude: 139.8 },
        { eventId: 'e2', title: 'Online', startTime: '2026-03-30T03:00:00Z' },
    ],
};

function renderActions(r: UserRecap = recap) {
    return render(
        <I18nextProvider i18n={i18n}>
            <RecapShareActions recap={r} avatarInitial="K" />
        </I18nextProvider>
    );
}

async function createGif() {
    fireEvent.click(screen.getByRole('button', { name: 'Create a GIF to share' }));
    await screen.findByRole('button', { name: 'Share on X' });
}

describe('RecapShareActions', () => {
    const originalCreate = URL.createObjectURL;
    const originalRevoke = URL.revokeObjectURL;

    beforeEach(async () => {
        await i18n.changeLanguage('en');
        mockRender.mockReset().mockResolvedValue(new Blob(['GIF89a'], { type: 'image/gif' }));
        URL.createObjectURL = jest.fn(() => 'blob:recap');
        URL.revokeObjectURL = jest.fn();
    });

    afterEach(() => {
        cleanup();
        URL.createObjectURL = originalCreate;
        URL.revokeObjectURL = originalRevoke;
        delete (navigator as Partial<Navigator>).canShare;
        delete (navigator as Partial<Navigator>).share;
        jest.restoreAllMocks();
    });

    it('renders nothing when no event has a location', () => {
        const { container } = renderActions({ ...recap, timeline: [recap.timeline[1]] });
        expect(container).toBeEmptyDOMElement();
    });

    it('renders only located stops into the GIF and shows a preview', async () => {
        renderActions();
        await createGif();

        expect(mockRender).toHaveBeenCalledWith(
            expect.objectContaining({
                avatarInitial: 'K',
                stops: [expect.objectContaining({ lat: 35.63, lng: 139.8, title: 'Live', venueName: 'Big Sight' })],
            })
        );
        expect(screen.getByAltText('Recap GIF preview')).toHaveAttribute('src', 'blob:recap');
    });

    it('saves the GIF and opens the X composer with the share text even when files can be shared', async () => {
        const share = jest.fn();
        Object.assign(navigator, { canShare: () => true, share });
        const open = jest.spyOn(window, 'open').mockReturnValue(null);
        const click = jest.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
        renderActions();
        await createGif();

        fireEvent.click(screen.getByRole('button', { name: 'Share on X' }));

        expect(share).not.toHaveBeenCalled();
        expect(click).toHaveBeenCalled();
        expect(open).toHaveBeenCalledWith(expect.stringContaining('https://x.com/intent/post?'), '_blank', 'noopener,noreferrer');
        const text = new URL(String(open.mock.calls[0][0])).searchParams.get('text');
        expect(text).toBe('2026 Recap\n🎫 2 events attended\n🏟️ 1 venue visited · top: Big Sight\n📍 1 region visited · top: Tokyo\n🎤 1 performer seen · top: #SomeBand\n\n#EventerMap');
    });
});
