import React from 'react';

export default function Brand() {
  return <span className="brand"><span className="brand-mark" aria-hidden="true">
    <svg width="25" height="27" viewBox="0 0 25 27" fill="none"><path d="M13 8C13 3 16 1 21 2c0 4-3 7-8 6Z" fill="currentColor"/><path d="M12.5 9C7 5 1 10 2 16c1 7 6 11 10.5 9C17 27 22 23 23 16c1-6-5-11-10.5-7Z" fill="currentColor"/><path d="M12.5 10 10 4" stroke="currentColor" strokeWidth="2" strokeLinecap="round"/></svg>
  </span><span>Fruitbar<span className="brand-caption">A little order. A lot of fresh.</span></span></span>;
}
