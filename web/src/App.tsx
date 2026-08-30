import { FeatureCards } from '@/components/landing/FeatureCards'
import { Footer } from '@/components/landing/Footer'
import { Hero } from '@/components/landing/Hero'
import { Nav } from '@/components/landing/Nav'

function App() {
  return (
    <div className="flex min-h-svh flex-col bg-background text-foreground">
      <Nav />
      <main className="flex-1">
        <Hero />
        <FeatureCards />
      </main>
      <Footer />
    </div>
  )
}

export default App
