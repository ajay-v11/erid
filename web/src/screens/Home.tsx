import { Link } from 'react-router';
import { Brand, Title } from '../ui/parts';
import { ChevronRight } from '../ui/icons';

// Step 1 has nothing behind sign-in yet: just the mark and a way to Settings.
export function Home() {
  return (
    <main className="screen">
      <div className="screen-top">
        <Brand dim />
        <Title lead="Signed" rest="in." />
        <div className="label section-label">Settings</div>
        <div className="list">
          <Link to="/settings/devices" className="row-link li">
            <div className="row">
              <div className="row-main">
                <div className="row-title">Devices and sign-in</div>
                <div className="row-meta">Where Erid is open, and how you get in</div>
              </div>
              <span className="chev">
                <ChevronRight />
              </span>
            </div>
          </Link>
        </div>
      </div>
    </main>
  );
}
