// Multibranch pipeline: runs for every branch and PR, reports status back to GitHub.
pipeline {
    agent any

    options {
        timestamps()
        timeout(time: 30, unit: 'MINUTES')
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '20'))
    }

    environment {
        SONAR_HOST_URL = 'http://sonarqube:9000'
        CI_DATABASE_URL = 'postgres://ci:ci_only_not_secret@ci-postgres:5432/moo_kratha_test?sslmode=disable'
    }

    stages {
        stage('API: lint') {
            steps {
                dir('apps/api') {
                    sh 'test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }'
                    sh 'golangci-lint run ./...'
                }
            }
        }

        stage('API: unit tests') {
            steps {
                dir('apps/api') {
                    sh 'go test ./internal/... -coverpkg=./internal/... -coverprofile=coverage-unit.out'
                }
            }
        }

        stage('API: migrations + integration tests') {
            steps {
                dir('apps/api') {
                    withEnv(["DATABASE_URL=${env.CI_DATABASE_URL}"]) {
                        sh 'go test -tags=integration ./tests/integration/... -coverpkg=./internal/...,./migrations/... -coverprofile=coverage-integration.out'
                    }
                }
            }
        }

        stage('Web: install') {
            steps {
                sh 'pnpm install --frozen-lockfile'
            }
        }

        stage('Web: format, lint, typecheck') {
            steps {
                dir('apps/web') {
                    sh 'pnpm format:check'
                    sh 'pnpm lint'
                    sh 'pnpm typecheck'
                }
            }
        }

        stage('Web: tests') {
            steps {
                dir('apps/web') {
                    sh 'pnpm test:coverage'
                }
            }
        }

        stage('Web: build') {
            steps {
                dir('apps/web') {
                    sh 'pnpm build'
                }
            }
        }

        stage('SonarQube: analysis + Quality Gate') {
            steps {
                withCredentials([string(credentialsId: 'sonar-token', variable: 'SONAR_TOKEN')]) {
                    // qualitygate.wait=true fails the build when a Quality Gate is not met.
                    sh '''
                        for app in api web; do
                          sonar-scanner \
                            -Dproject.settings=apps/$app/sonar-project.properties \
                            -Dsonar.projectBaseDir=apps/$app \
                            -Dsonar.host.url=$SONAR_HOST_URL \
                            -Dsonar.token=$SONAR_TOKEN \
                            -Dsonar.qualitygate.wait=true \
                            -Dsonar.qualitygate.timeout=300
                        done
                    '''
                }
            }
        }
    }

    post {
        always {
            cleanWs(deleteDirs: true, notFailBuild: true, patterns: [[pattern: '**/node_modules/**', type: 'EXCLUDE']])
        }
        failure {
            echo 'Pipeline failed: check the stage log or the Quality Gate at http://localhost:9000'
        }
    }
}
